package receptionbotweb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	slackAPIBase = "https://slack.com/api/"
	// users.list is rate limited (Tier 2), so the directory is cached rather than fetched per keystroke.
	slackUsersTTL = 10 * time.Minute
)

type slackUser struct {
	ID          string
	Name        string
	RealName    string
	DisplayName string
	Image       string
}

func (u slackUser) toMap() map[string]interface{} {
	return map[string]interface{}{
		"id":           u.ID,
		"name":         u.Name,
		"real_name":    u.RealName,
		"display_name": u.DisplayName,
		"image":        u.Image,
	}
}

type slackClient struct {
	token   string
	baseURL string
	http    *http.Client

	mu        sync.Mutex
	users     []slackUser
	fetchedAt time.Time
}

func newSlackClient(token string) *slackClient {
	return &slackClient{token: token, baseURL: slackAPIBase, http: &http.Client{Timeout: 15 * time.Second}}
}

// call POSTs a form-encoded request to a Slack Web API method and decodes the response into out.
func (c *slackClient) call(ctx context.Context, method string, params url.Values, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+method, strings.NewReader(params.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("slack %s: HTTP %s", method, resp.Status)
	}

	var body json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return fmt.Errorf("slack %s: decoding response: %w", method, err)
	}
	var status struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &status); err != nil {
		return fmt.Errorf("slack %s: decoding response: %w", method, err)
	}
	if !status.OK {
		return fmt.Errorf("slack %s: %s", method, status.Error)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(body, out)
}

// Users returns active, human members of the workspace, using a cached copy when fresh.
func (c *slackClient) Users(ctx context.Context) ([]slackUser, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.users != nil && time.Since(c.fetchedAt) < slackUsersTTL {
		return c.users, nil
	}

	var users []slackUser
	cursor := ""
	for {
		params := url.Values{"limit": {"200"}}
		if cursor != "" {
			params.Set("cursor", cursor)
		}
		var page struct {
			Members []struct {
				ID      string `json:"id"`
				Name    string `json:"name"`
				Deleted bool   `json:"deleted"`
				IsBot   bool   `json:"is_bot"`
				Profile struct {
					RealName    string `json:"real_name"`
					DisplayName string `json:"display_name"`
					Image72     string `json:"image_72"`
				} `json:"profile"`
			} `json:"members"`
			ResponseMetadata struct {
				NextCursor string `json:"next_cursor"`
			} `json:"response_metadata"`
		}
		if err := c.call(ctx, "users.list", params, &page); err != nil {
			return nil, err
		}
		for _, m := range page.Members {
			if m.Deleted || m.IsBot || m.ID == "USLACKBOT" {
				continue
			}
			users = append(users, slackUser{
				ID:          m.ID,
				Name:        m.Name,
				RealName:    m.Profile.RealName,
				DisplayName: m.Profile.DisplayName,
				Image:       m.Profile.Image72,
			})
		}
		cursor = page.ResponseMetadata.NextCursor
		if cursor == "" {
			break
		}
	}

	c.users = users
	c.fetchedAt = time.Now()
	return users, nil
}

// SendDM posts a direct message from the bot to the given user.
func (c *slackClient) SendDM(ctx context.Context, userID, text string) error {
	return c.call(ctx, "chat.postMessage", url.Values{"channel": {userID}, "text": {text}}, nil)
}
