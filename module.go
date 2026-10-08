package receptionbotweb

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"github.com/erh/vmodutils"
	"go.viam.com/rdk/components/generic"
	"go.viam.com/rdk/logging"
	"go.viam.com/rdk/resource"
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

func NewServer(_ context.Context, _ resource.Dependencies, rawConf resource.Config, logger logging.Logger) (resource.Resource, error) {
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

	isLocalCookie := &http.Cookie{Name: "is_local", Value: "true"}
	m, err := vmodutils.NewWebModuleWithCookies(rawConf.ResourceName(), fs, logger, []*http.Cookie{isLocalCookie})
	if err != nil {
		return nil, err
	}
	if err := m.Start(port); err != nil {
		return nil, err
	}
	return &server{Resource: m, slack: newSlackClient(conf.SlackBotToken)}, nil
}

// server wraps the static web module and adds DoCommands the frontend uses to reach Slack,
// so the bot token never leaves the machine.
type server struct {
	resource.Resource
	slack *slackClient
}

func (s *server) DoCommand(ctx context.Context, cmd map[string]any) (map[string]any, error) {
	switch cmd["command"] {
	case "list_slack_users":
		users, err := s.slack.Users(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]any, len(users))
		for i, u := range users {
			out[i] = u.toMap()
		}
		return map[string]any{"users": out}, nil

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

	default:
		return nil, fmt.Errorf("unknown command %v", cmd["command"])
	}
}
