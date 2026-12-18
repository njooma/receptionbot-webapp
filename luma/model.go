package luma

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	// Embedded so timezone lookups work on machines without system tzdata.
	_ "time/tzdata"

	"go.viam.com/rdk/logging"
	"go.viam.com/rdk/resource"
	"go.viam.com/rdk/services/generic"
)

var Model = resource.NewModel("njooma", "receptionbot-web", "luma")

type Config struct {
	LumaAPIKey string `json:"luma_api_key"`
}

type luma struct {
	resource.Named
	resource.AlwaysRebuild
	client ClientWithResponsesInterface
}

func (c *Config) Validate(path string) ([]string, []string, error) {
	if c.LumaAPIKey == "" {
		return nil, nil, resource.NewConfigValidationFieldRequiredError(path, "luma_api_key")
	}
	return nil, nil, nil
}

func init() {
	resource.RegisterService(generic.API, Model,
		resource.Registration[resource.Resource, *Config]{
			Constructor: NewLuma,
		},
	)
}

func NewLuma(ctx context.Context, _ resource.Dependencies, rawConf resource.Config, logger logging.Logger) (resource.Resource, error) {
	conf, err := resource.NativeConfig[*Config](rawConf)
	if err != nil {
		return nil, err
	}
	client, err := NewClientWithResponses("https://public-api.luma.com", WithRequestEditorFn(func(ctx context.Context, req *http.Request) error {
		req.Header.Set("x-luma-api-key", conf.LumaAPIKey)
		return nil
	}))
	l := &luma{
		Named:  rawConf.ResourceName().AsNamed(),
		client: client,
	}
	return l, nil
}

func (l *luma) Close(ctx context.Context) error {
	return nil
}

type DoCommandKey string

const (
	ListCommands DoCommandKey = "list_commands"
	ListEvents   DoCommandKey = "list_events"
	GetEvent     DoCommandKey = "get_event"
	ListGuests   DoCommandKey = "list_guests"
)

func (l *luma) DoCommand(ctx context.Context, cmd map[string]any) (map[string]any, error) {
	command, _ := cmd["command"].(string)
	switch DoCommandKey(command) {
	case ListCommands:
		return map[string]any{"response": map[string]any{"commands": []DoCommandKey{ListCommands, ListEvents, GetEvent, ListGuests}}}, nil
	case ListEvents:
		var params GetV1CalendarsEventsListParams
		if raw, ok := cmd["params"]; ok {
			b, err := json.Marshal(raw)
			if err != nil {
				return nil, fmt.Errorf("could not load events: %w", err)
			}
			if err := json.Unmarshal(b, &params); err != nil {
				return nil, fmt.Errorf("could not load events: invalid params: %w", err)
			}
		}
		response, err := l.client.GetV1CalendarsEventsListWithResponse(ctx, &params)
		if err != nil {
			return nil, fmt.Errorf("could not load events: %w", err)
		}
		if response.JSON200 == nil {
			return nil, fmt.Errorf("could not load events: unexpected status %s: %s", response.Status(), response.Body)
		}
		events := make([]any, 0, len(response.JSON200.Entries))
		for _, entry := range response.JSON200.Entries {
			event, err := entry.AsEvent()
			if err != nil {
				return nil, fmt.Errorf("could not load events: decoding event: %w", err)
			}
			e, err := event.AsEventForView()
			if err != nil {
				return nil, fmt.Errorf("could not load events: decoding event: %w", err)
			}
			m, err := toJSONMap(e)
			if err != nil {
				return nil, fmt.Errorf("could not load events: encoding event: %w", err)
			}
			events = append(events, m)
		}
		return map[string]any{"events": events}, nil
	case GetEvent:
		event_id, _ := cmd["event_id"].(string)
		params := GetV1EventsGetParams{EventId: event_id}
		response, err := l.client.GetV1EventsGetWithResponse(ctx, &params)
		if err != nil {
			return nil, fmt.Errorf("could not load event: %w", err)
		}
		if response.JSON200 == nil {
			return nil, fmt.Errorf("could not load event: unexpected status %s: %s", response.Status(), response.Body)
		}
		event, err := response.JSON200.AsEventDetailForView()
		if err != nil {
			return nil, fmt.Errorf("could not load event: decoding event: %w", err)
		}
		m, err := toJSONMap(event)
		if err != nil {
			return nil, fmt.Errorf("could not load event: encoding event: %w", err)
		}
		return map[string]any{"event": m}, nil
	case ListGuests:
		eventId, _ := cmd["event_id"].(string)
		approved := GetV1EventsGuestsListParamsApprovalStatusApproved
		sortCol := GetV1EventsGuestsListParamsSortColumnName
		sortDir := GetV1EventsGuestsListParamsSortDirectionAscNullsLast
		params := GetV1EventsGuestsListParams{EventId: eventId, ApprovalStatus: &approved, SortColumn: &sortCol, SortDirection: &sortDir}
		response, err := l.client.GetV1EventsGuestsListWithResponse(ctx, &params)
		if err != nil {
			return nil, fmt.Errorf("could not load guests: %w", err)
		}
		if response.JSON200 == nil {
			return nil, fmt.Errorf("could not load guests: unexpected status %s: %s", response.Status(), response.Body)
		}
		guests := make([]any, 0, len(response.JSON200.Entries))
		for _, entry := range response.JSON200.Entries {
			m, err := toJSONMap(entry)
			if err != nil {
				return nil, fmt.Errorf("could not load guests: encoding guest: %w", err)
			}
			guests = append(guests, m)
		}
		return map[string]any{"guests": guests}, nil
	default:
		return nil, fmt.Errorf("unknown command %v", cmd["command"])
	}
}

// toJSONMap converts v to a map via its JSON encoding so it can be returned from DoCommand.
// Viam converts structs by reflecting over exported fields, which drops the data that generated
// union types keep in unexported fields and turns time.Time into an empty object. Going through
// JSON uses the generated MarshalJSON methods, so every field survives and times become RFC 3339.
func toJSONMap(v any) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}
