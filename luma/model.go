package luma

import (
	"context"
	"fmt"
	"net/http"
	"time"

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
)

func (l *luma) DoCommand(ctx context.Context, cmd map[string]any) (map[string]any, error) {
	command, _ := cmd["command"].(string)
	switch DoCommandKey(command) {
	case ListCommands:
		return map[string]any{"response": map[string]any{"commands": []DoCommandKey{ListCommands, ListEvents, GetEvent}}}, nil
	case ListEvents:
		const tz = "America/New_York"
		loc, err := time.LoadLocation(tz)
		if err != nil {
			return nil, fmt.Errorf("could not load events: %w", err)
		}
		y, m, d := time.Now().In(loc).Date()
		after := time.Date(y, m, d, 0, 0, 0, 0, loc)
		before := after.Add(24 * 7 * time.Hour)
		params := GetV1CalendarsEventsListParams{After: &after, Before: &before}
		response, err := l.client.GetV1CalendarsEventsListWithResponse(ctx, &params)
		if err != nil {
			return nil, err
		}
		if response.JSON200 == nil {
			return nil, fmt.Errorf("luma list events: unexpected status %s: %s", response.Status(), response.Body)
		}
		events := make([]any, 0, len(response.JSON200.Entries))
		for _, entry := range response.JSON200.Entries {
			event, err := entry.AsEvent()
			if err != nil {
				return nil, fmt.Errorf("luma list events: decoding event: %w", err)
			}
			e, err := event.AsEventForManage()
			if err != nil {
				return nil, fmt.Errorf("luma list events: decoding event: %w", err)
			}
			events = append(events, map[string]any{
				"id":        e.Id,
				"name":      e.Name,
				"start_at":  e.StartAt.In(loc).Format(time.RFC3339),
				"cover_url": e.CoverUrl,
			})
		}
		return map[string]any{"events": events}, nil
	case GetEvent:
		return nil, nil
	default:
		return nil, fmt.Errorf("unknown command %v", cmd["command"])
	}
}
