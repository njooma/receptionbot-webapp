package receptionbotweb

import (
	"context"
	"crypto/tls"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	// Embedded so timezone lookups work on machines without system tzdata.
	_ "time/tzdata"

	"github.com/erh/vmodutils"
	"go.viam.com/rdk/components/generic"
	"go.viam.com/rdk/logging"
	"go.viam.com/rdk/resource"
	rutils "go.viam.com/rdk/utils"
)

//go:embed all:dist
var staticFS embed.FS

func distFS() (fs.FS, error) {
	return fs.Sub(staticFS, "dist")
}

var Model = resource.NewModel("njooma", "receptionbot-web", "webapp")

type Config struct {
	Port          *int   `json:"port,omitempty"`
	SlackBotToken string `json:"slack_bot_token"`
	// DBPath overrides where the SQLite database lives; defaults to $VIAM_MODULE_DATA/receptionbot.db.
	DBPath string `json:"db_path,omitempty"`
}

func (c *Config) Validate(path string) ([]string, []string, error) {
	if c.SlackBotToken == "" {
		return nil, nil, resource.NewConfigValidationFieldRequiredError(path, "slack_bot_token")
	}
	return nil, nil, nil
}

func init() {
	resource.RegisterComponent(generic.API, Model,
		resource.Registration[resource.Resource, *Config]{
			Constructor: NewServer,
		},
	)
}

func NewServer(ctx context.Context, _ resource.Dependencies, rawConf resource.Config, logger logging.Logger) (resource.Resource, error) {
	conf, err := resource.NativeConfig[*Config](rawConf)
	if err != nil {
		return nil, err
	}

	fs, err := distFS()
	if err != nil {
		return nil, err
	}

	port := 8888
	if conf.Port != nil {
		port = *conf.Port
	}

	dbPath := conf.DBPath
	if dbPath == "" {
		dataDir := os.Getenv("VIAM_MODULE_DATA")
		if dataDir == "" {
			logger.Warn("VIAM_MODULE_DATA is not set; storing database in the working directory")
		}
		dbPath = filepath.Join(dataDir, "receptionbot.db")
	}
	st, err := openStore(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening database %s: %w", dbPath, err)
	}

	isLocalCookie := &http.Cookie{Name: "is_local", Value: "true"}
	_, web, err := vmodutils.PrepInModuleServer(fs, logger.Sublogger("accessLog"), []*http.Cookie{isLocalCookie})
	if err != nil {
		_ = st.Close()
		return nil, err
	}
	if err := serve(web, port, machineCert(logger), logger); err != nil {
		_ = st.Close()
		return nil, err
	}
	return &server{
		Named: rawConf.ResourceName().AsNamed(),
		web:   web,
		slack: newSlackClient(conf.SlackBotToken),
		store: st,
	}, nil
}

// machineCert returns a loader for the machine's viam.cloud certificate, or nil (meaning serve plain
// HTTP) if it can't be loaded.
func machineCert(logger logging.Logger) *certLoader {
	partID := os.Getenv(rutils.MachinePartIDEnvVar)
	if partID == "" {
		logger.Warnf("%s is not set; serving the webapp over plain HTTP", rutils.MachinePartIDEnvVar)
		return nil
	}
	certs, err := newCertLoader(cachedCloudConfigPath(partID), logger)
	if err != nil {
		logger.Warnw("couldn't load the machine's TLS certificate; serving the webapp over plain HTTP", "error", err)
		return nil
	}
	return certs
}

// serve starts web on port, over TLS when certs is non-nil. The port is bound up front so a conflict
// fails the resource instead of only showing up in the logs.
func serve(web *http.Server, port int, certs *certLoader, logger logging.Logger) error {
	if certs != nil {
		web.TLSConfig = &tls.Config{GetCertificate: certs.GetCertificate, MinVersion: tls.VersionTLS12}
	}

	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return err
	}
	scheme := "http"
	if certs != nil {
		scheme = "https"
	}
	logger.Infof("serving webapp on %s://%s", scheme, ln.Addr())

	go func() {
		var err error
		if certs != nil {
			err = web.ServeTLS(ln, "", "")
		} else {
			err = web.Serve(ln)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Errorf("webapp server stopped: %v", err)
		}
	}()
	return nil
}

// server wraps the static web module and adds DoCommands the frontend uses to reach Slack,
// so the bot token never leaves the machine.
type server struct {
	resource.Named
	resource.AlwaysRebuild
	web   *http.Server
	slack *slackClient
	store *store
}

func (s *server) Close(ctx context.Context) error {
	return errors.Join(s.web.Close(), s.store.Close())
}

// toResponse converts v into the plain map/slice/scalar shape DoCommand must return
// (it's sent as a protobuf Struct), using the json tags on v's types for field names.
func toResponse(v any) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// fromRequest decodes a DoCommand payload into v using v's json tags; the inverse of toResponse.
func fromRequest(cmd map[string]any, v any) error {
	b, err := json.Marshal(cmd)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("invalid %v request: %w", cmd["command"], err)
	}
	return nil
}

// locationArg reads the optional "timezone" argument. "Today" depends on where reception is, so the
// webapp may pass its IANA timezone (e.g. Intl.DateTimeFormat().resolvedOptions().timeZone);
// otherwise the machine's is used.
func locationArg(cmd map[string]any) (*time.Location, error) {
	tz, _ := cmd["timezone"].(string)
	if tz == "" {
		return time.Local, nil
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", tz, err)
	}
	return loc, nil
}

// idArg reads an integer ID argument. Numbers arrive as float64 since DoCommand payloads are protobuf Structs.
func idArg(cmd map[string]any, key string) (int64, error) {
	id, ok := cmd[key].(float64)
	if !ok || id != math.Trunc(id) {
		return 0, fmt.Errorf("%v requires an integer %s, got %v", cmd["command"], key, cmd[key])
	}
	return int64(id), nil
}

// lookupEvent is GetEvent with a not-found error that names the ID.
func (s *server) lookupEvent(ctx context.Context, id int64) (Event, error) {
	event, err := s.store.GetEvent(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return Event{}, fmt.Errorf("event %d not found", id)
	}
	return event, err
}

// dayBounds returns the start of the day containing t in loc and the start of the following day.
func dayBounds(t time.Time, loc *time.Location) (time.Time, time.Time) {
	t = t.In(loc)
	start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	return start, start.AddDate(0, 0, 1)
}

func (s *server) DoCommand(ctx context.Context, cmd map[string]any) (map[string]any, error) {
	switch cmd["command"] {
	case "list_slack_users":
		users, err := s.slack.Users(ctx)
		if err != nil {
			return nil, err
		}
		return toResponse(map[string]any{"users": users})

	case "notify_host":
		hostID, _ := cmd["host_id"].(string)
		guestName, _ := cmd["guest_name"].(string)
		guestName = strings.TrimSpace(guestName)
		if hostID == "" || guestName == "" {
			return nil, errors.New("notify_host requires host_id and guest_name")
		}
		// Only message known workspace members, not arbitrary channels.
		users, err := s.slack.Users(ctx)
		if err != nil {
			return nil, err
		}
		known := false
		for _, u := range users {
			if u.ID == hostID {
				known = true
				break
			}
		}
		if !known {
			return nil, fmt.Errorf("unknown host %q", hostID)
		}
		if err := s.slack.SendDM(ctx, hostID, fmt.Sprintf(":wave: Your guest *%s* has arrived at reception.", guestName)); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil

	case "list_events":
		events, err := s.store.ListEvents(ctx)
		if err != nil {
			return nil, err
		}
		return toResponse(map[string]any{"events": events})

	case "list_todays_events":
		loc, err := locationArg(cmd)
		if err != nil {
			return nil, err
		}
		from, before := dayBounds(time.Now(), loc)
		filter := EventFilter{StartsFrom: &from, StartsBefore: &before}
		// Optional; omitted or null lists both public and private events.
		if v, ok := cmd["is_public"]; ok && v != nil {
			isPublic, ok := v.(bool)
			if !ok {
				return nil, fmt.Errorf("is_public must be a boolean, got %T", v)
			}
			filter.IsPublic = &isPublic
		}
		events, err := s.store.FilterEvents(ctx, filter)
		if err != nil {
			return nil, err
		}
		return toResponse(map[string]any{"events": events})

	case "get_event":
		id, err := idArg(cmd, "id")
		if err != nil {
			return nil, err
		}
		event, err := s.lookupEvent(ctx, id)
		if err != nil {
			return nil, err
		}
		return toResponse(map[string]any{"event": event})

	case "get_event_guests":
		eventID, err := idArg(cmd, "event_id")
		if err != nil {
			return nil, err
		}
		// Distinguish "no such event" from "event with no guests".
		if _, err := s.lookupEvent(ctx, eventID); err != nil {
			return nil, err
		}
		guests, err := s.store.ListGuests(ctx, eventID)
		if err != nil {
			return nil, err
		}
		return toResponse(map[string]any{"guests": guests})

	case "check_in_guest":
		guestID, err := idArg(cmd, "guest_id")
		if err != nil {
			return nil, err
		}
		// Idempotent: checking in again keeps the original check-in time.
		guest, err := s.store.CheckInGuest(ctx, guestID)
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("guest %d not found", guestID)
		} else if err != nil {
			return nil, err
		}
		return toResponse(map[string]any{"guest": guest})

	case "update_guest":
		guestID, err := idArg(cmd, "guest_id")
		if err != nil {
			return nil, err
		}
		var req struct {
			Name  string  `json:"name"`
			Email *string `json:"email"`
			// Must be a JSON object (or null to clear it).
			Extra map[string]any `json:"extra"`
		}
		if err := fromRequest(cmd, &req); err != nil {
			return nil, err
		}
		existing, err := s.store.GetGuest(ctx, guestID)
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("guest %d not found", guestID)
		} else if err != nil {
			return nil, err
		}
		// Moving a guest between events isn't supported here, so keep their current event.
		guest, err := s.store.UpdateGuest(ctx, Guest{
			ID:      guestID,
			EventID: existing.EventID,
			Name:    req.Name,
			Email:   req.Email,
			Extra:   req.Extra,
		})
		if err != nil {
			return nil, err
		}
		return toResponse(map[string]any{"guest": guest})

	case "create_event":
		var req struct {
			Name     string    `json:"name"`
			StartsAt time.Time `json:"starts_at"`
			Contact  string    `json:"contact"`
			// Defaults to true when omitted or null.
			IsPublic     *bool   `json:"is_public"`
			PrimaryColor *string `json:"primary_color"`
			// Base64 in the request; encoding/json decodes it to raw bytes.
			Icon   []byte  `json:"icon"`
			Guests []Guest `json:"guests"`
		}
		if err := fromRequest(cmd, &req); err != nil {
			return nil, err
		}
		event := Event{
			Name:         req.Name,
			StartsAt:     req.StartsAt,
			Contact:      req.Contact,
			IsPublic:     req.IsPublic == nil || *req.IsPublic,
			PrimaryColor: req.PrimaryColor,
			Icon:         req.Icon,
		}
		event, guests, err := s.store.CreateEventWithGuests(ctx, event, req.Guests)
		if err != nil {
			return nil, err
		}
		return toResponse(map[string]any{"event": event, "guests": guests})

	case "update_event":
		id, err := idArg(cmd, "id")
		if err != nil {
			return nil, err
		}
		var req struct {
			Name     string    `json:"name"`
			StartsAt time.Time `json:"starts_at"`
			Contact  string    `json:"contact"`
			// Required, unlike create_event, so a client that omits it can't silently make an event public.
			IsPublic     *bool   `json:"is_public"`
			PrimaryColor *string `json:"primary_color"`
			// Base64 in the request; null or omitted removes the icon.
			Icon []byte `json:"icon"`
			// Optional guest changes, applied in the same transaction as the event update.
			AddGuests      []Guest `json:"add_guests"`
			RemoveGuestIDs []int64 `json:"remove_guest_ids"`
		}
		if err := fromRequest(cmd, &req); err != nil {
			return nil, err
		}
		if req.IsPublic == nil {
			return nil, errors.New("update_event requires is_public")
		}
		event, added, err := s.store.UpdateEventWithGuests(ctx, Event{
			ID:           id,
			Name:         req.Name,
			StartsAt:     req.StartsAt,
			Contact:      req.Contact,
			IsPublic:     *req.IsPublic,
			PrimaryColor: req.PrimaryColor,
			Icon:         req.Icon,
		}, req.AddGuests, req.RemoveGuestIDs)
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("event %d not found", id)
		} else if err != nil {
			return nil, err
		}
		return toResponse(map[string]any{"event": event, "added_guests": added})

	default:
		return nil, fmt.Errorf("unknown command %v", cmd["command"])
	}
}
