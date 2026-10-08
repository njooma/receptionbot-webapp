package receptionbotweb

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServerDoCommand(t *testing.T) {
	var dms []map[string]string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer xoxb-test" {
			t.Errorf("missing bot token, got %q", r.Header.Get("Authorization"))
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		var resp interface{}
		switch r.URL.Path {
		case "/users.list":
			if r.Form.Get("cursor") == "" {
				resp = map[string]interface{}{
					"ok": true,
					"members": []interface{}{
						map[string]interface{}{"id": "U1", "name": "ada", "profile": map[string]interface{}{"real_name": "Ada Lovelace"}},
						map[string]interface{}{"id": "B1", "name": "bot", "is_bot": true},
						map[string]interface{}{"id": "U0", "name": "gone", "deleted": true},
					},
					"response_metadata": map[string]interface{}{"next_cursor": "page2"},
				}
			} else {
				resp = map[string]interface{}{
					"ok":      true,
					"members": []interface{}{map[string]interface{}{"id": "U2", "name": "grace"}},
				}
			}
		case "/chat.postMessage":
			dms = append(dms, map[string]string{"channel": r.Form.Get("channel"), "text": r.Form.Get("text")})
			resp = map[string]interface{}{"ok": true}
		default:
			resp = map[string]interface{}{"ok": false, "error": "unknown_method"}
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer fake.Close()

	slack := newSlackClient("xoxb-test")
	slack.baseURL = fake.URL + "/"
	s := &server{slack: slack}
	ctx := context.Background()

	out, err := s.DoCommand(ctx, map[string]interface{}{"command": "list_slack_users"})
	if err != nil {
		t.Fatal(err)
	}
	users := out["users"].([]interface{})
	if len(users) != 2 || users[0].(map[string]interface{})["id"] != "U1" || users[1].(map[string]interface{})["id"] != "U2" {
		t.Fatalf("expected active humans U1 and U2 across both pages, got %v", users)
	}

	if _, err := s.DoCommand(ctx, map[string]interface{}{"command": "notify_host", "host_id": "U2", "guest_name": " Alan "}); err != nil {
		t.Fatal(err)
	}
	if len(dms) != 1 || dms[0]["channel"] != "U2" || dms[0]["text"] != ":wave: Your guest *Alan* has arrived at reception." {
		t.Fatalf("unexpected DMs: %v", dms)
	}

	if _, err := s.DoCommand(ctx, map[string]interface{}{"command": "notify_host", "host_id": "C123", "guest_name": "Alan"}); err == nil {
		t.Fatal("expected error notifying an unknown host")
	}
	if _, err := s.DoCommand(ctx, map[string]interface{}{"command": "notify_host", "host_id": "U1", "guest_name": "  "}); err == nil {
		t.Fatal("expected error for blank guest name")
	}
	if len(dms) != 1 {
		t.Fatalf("rejected notifications should not send DMs, got %v", dms)
	}
}
