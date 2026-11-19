package receptionbotweb

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/structpb"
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
		var resp any
		switch r.URL.Path {
		case "/users.list":
			if r.Form.Get("cursor") == "" {
				resp = map[string]any{
					"ok": true,
					"members": []any{
						map[string]any{"id": "U1", "name": "ada", "profile": map[string]any{"real_name": "Ada Lovelace"}},
						map[string]any{"id": "B1", "name": "bot", "is_bot": true},
						map[string]any{"id": "U0", "name": "gone", "deleted": true},
					},
					"response_metadata": map[string]any{"next_cursor": "page2"},
				}
			} else {
				resp = map[string]any{
					"ok":      true,
					"members": []any{map[string]any{"id": "U2", "name": "grace"}},
				}
			}
		case "/chat.postMessage":
			dms = append(dms, map[string]string{"channel": r.Form.Get("channel"), "text": r.Form.Get("text")})
			resp = map[string]any{"ok": true}
		default:
			resp = map[string]any{"ok": false, "error": "unknown_method"}
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer fake.Close()

	slack := newSlackClient("xoxb-test")
	slack.baseURL = fake.URL + "/"
	s := &server{slack: slack}
	ctx := context.Background()

	out, err := s.DoCommand(ctx, map[string]any{"command": "list_slack_users"})
	if err != nil {
		t.Fatal(err)
	}
	users := out["users"].([]any)
	if len(users) != 2 || users[0].(map[string]any)["id"] != "U1" || users[1].(map[string]any)["id"] != "U2" {
		t.Fatalf("expected active humans U1 and U2 across both pages, got %v", users)
	}

	if _, err := s.DoCommand(ctx, map[string]any{"command": "notify_host", "host_id": "U2", "guest_name": " Alan "}); err != nil {
		t.Fatal(err)
	}
	if len(dms) != 1 || dms[0]["channel"] != "U2" || dms[0]["text"] != ":wave: Your guest *Alan* has arrived at reception." {
		t.Fatalf("unexpected DMs: %v", dms)
	}

	if _, err := s.DoCommand(ctx, map[string]any{"command": "notify_host", "host_id": "C123", "guest_name": "Alan"}); err == nil {
		t.Fatal("expected error notifying an unknown host")
	}
	if _, err := s.DoCommand(ctx, map[string]any{"command": "notify_host", "host_id": "U1", "guest_name": "  "}); err == nil {
		t.Fatal("expected error for blank guest name")
	}
	if len(dms) != 1 {
		t.Fatalf("rejected notifications should not send DMs, got %v", dms)
	}
}

func TestDayBounds(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	// 2026-11-01 is the fall-back DST change in New York, so that day is 25 hours long.
	from, before := dayBounds(time.Date(2026, 11, 1, 23, 30, 0, 0, ny), ny)
	if want := time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC); !from.Equal(want) {
		t.Errorf("from = %v, want %v", from.UTC(), want)
	}
	if want := time.Date(2026, 11, 2, 5, 0, 0, 0, time.UTC); !before.Equal(want) {
		t.Errorf("before = %v, want %v", before.UTC(), want)
	}
	// The same instant falls on a different calendar day in UTC.
	from, _ = dayBounds(time.Date(2026, 11, 1, 23, 30, 0, 0, ny), time.UTC)
	if want := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC); !from.Equal(want) {
		t.Errorf("UTC from = %v, want %v", from, want)
	}
}

func TestListTodaysEvents(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	s := &server{store: st}

	tz := "Pacific/Kiritimati" // UTC+14, so "today" there differs from UTC for most of the day.
	loc, err := time.LoadLocation(tz)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.DoCommand(ctx, map[string]any{"command": "list_todays_events", "timezone": tz})
	if err != nil {
		t.Fatal(err)
	}
	if events, ok := out["events"].([]any); !ok || len(events) != 0 {
		t.Fatalf("expected empty list (not null) with no events, got %#v", out["events"])
	}

	from, before := dayBounds(time.Now(), loc)
	for _, e := range []Event{
		{Name: "yesterday", StartsAt: from.Add(-time.Second), Contact: "U1"},
		{Name: "midnight", StartsAt: from, Contact: "U1", PrimaryColor: new("#123abc")},
		{Name: "late", StartsAt: before.Add(-time.Second), Contact: "U2", IsPublic: true},
		{Name: "tomorrow", StartsAt: before, Contact: "U1"},
	} {
		if _, err := st.CreateEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
	}

	out, err = s.DoCommand(ctx, map[string]any{"command": "list_todays_events", "timezone": tz})
	if err != nil {
		t.Fatal(err)
	}
	// DoCommand results are sent to the webapp as a protobuf Struct.
	if _, err := structpb.NewStruct(out); err != nil {
		t.Fatalf("result is not protobuf-serializable: %v", err)
	}
	events := out["events"].([]any)
	if len(events) != 2 {
		t.Fatalf("expected 2 events today, got %v", events)
	}
	first, second := events[0].(map[string]any), events[1].(map[string]any)
	if first["name"] != "midnight" || first["primary_color"] != "#123abc" || first["starts_at"] != from.UTC().Format(time.RFC3339) {
		t.Errorf("unexpected first event: %v", first)
	}
	if second["name"] != "late" || second["primary_color"] != nil || second["is_public"] != true {
		t.Errorf("unexpected second event: %v", second)
	}

	for _, tc := range []struct {
		isPublic any
		want     []string
	}{
		{true, []string{"late"}},
		{false, []string{"midnight"}},
		{nil, []string{"midnight", "late"}},
	} {
		out, err := s.DoCommand(ctx, map[string]any{"command": "list_todays_events", "timezone": tz, "is_public": tc.isPublic})
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range out["events"].([]any) {
			names = append(names, e.(map[string]any)["name"].(string))
		}
		if !slices.Equal(names, tc.want) {
			t.Errorf("is_public=%v: got %v, want %v", tc.isPublic, names, tc.want)
		}
	}
	if _, err := s.DoCommand(ctx, map[string]any{"command": "list_todays_events", "is_public": "true"}); err == nil {
		t.Error("expected error for non-boolean is_public")
	}

	if _, err := s.DoCommand(ctx, map[string]any{"command": "list_todays_events", "timezone": "Mars/Olympus_Mons"}); err == nil {
		t.Error("expected error for invalid timezone")
	}
	if _, err := s.DoCommand(ctx, map[string]any{"command": "list_todays_events"}); err != nil {
		t.Errorf("expected default timezone to work, got %v", err)
	}
}

func TestToResponseGuest(t *testing.T) {
	checkedIn := time.Date(2026, 11, 14, 18, 30, 0, 0, time.UTC)
	email := "ada@example.com"
	out, err := toResponse(map[string]any{"guests": []Guest{
		{ID: 1, EventID: 2, Name: "Ada", Email: &email, Extra: map[string]any{"tshirt": "L", "sizes": []string{"S"}}, CheckedInAt: &checkedIn},
		{ID: 3, EventID: 2, Name: "Bob"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := structpb.NewStruct(out); err != nil {
		t.Fatalf("result is not protobuf-serializable: %v", err)
	}
	guests := out["guests"].([]any)
	ada, bob := guests[0].(map[string]any), guests[1].(map[string]any)
	if ada["event_id"] != float64(2) || ada["email"] != email || ada["checked_in_at"] != "2026-11-14T18:30:00Z" ||
		ada["extra"].(map[string]any)["tshirt"] != "L" {
		t.Errorf("unexpected guest: %v", ada)
	}
	if bob["email"] != nil || bob["extra"] != nil || bob["checked_in_at"] != nil {
		t.Errorf("expected unset optionals to be null, got %v", bob)
	}
}

func TestGetEvent(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	s := &server{store: st}

	e, err := st.CreateEvent(ctx, Event{Name: "Launch", StartsAt: time.Date(2026, 11, 14, 18, 30, 0, 0, time.UTC), Contact: "U1", IsPublic: true})
	if err != nil {
		t.Fatal(err)
	}

	out, err := s.DoCommand(ctx, map[string]any{"command": "get_event", "id": float64(e.ID)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := structpb.NewStruct(out); err != nil {
		t.Fatalf("result is not protobuf-serializable: %v", err)
	}
	got := out["event"].(map[string]any)
	if got["id"] != float64(e.ID) || got["name"] != "Launch" || got["starts_at"] != "2026-11-14T18:30:00Z" {
		t.Errorf("unexpected event: %v", got)
	}

	for _, id := range []any{nil, "1", 1.5} {
		if _, err := s.DoCommand(ctx, map[string]any{"command": "get_event", "id": id}); err == nil {
			t.Errorf("expected error for id %#v", id)
		}
	}
	if _, err := s.DoCommand(ctx, map[string]any{"command": "get_event", "id": float64(999)}); err == nil {
		t.Error("expected error for missing event")
	}
}

func TestGetEventGuests(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	s := &server{store: st}

	e, err := st.CreateEvent(ctx, Event{Name: "Launch", StartsAt: time.Now(), Contact: "U1"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.CreateEvent(ctx, Event{Name: "Other", StartsAt: time.Now(), Contact: "U1"})
	if err != nil {
		t.Fatal(err)
	}

	cmd := map[string]any{"command": "get_event_guests", "event_id": float64(e.ID)}
	out, err := s.DoCommand(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if guests, ok := out["guests"].([]any); !ok || len(guests) != 0 {
		t.Fatalf("expected empty list (not null) for event with no guests, got %#v", out["guests"])
	}

	email := "bob@example.com"
	for _, g := range []Guest{
		{EventID: e.ID, Name: "bob", Email: &email},
		{EventID: e.ID, Name: "Ada", Extra: map[string]any{"tshirt": "L"}},
		{EventID: other.ID, Name: "Someone else"},
	} {
		if _, err := st.AddGuest(ctx, g); err != nil {
			t.Fatal(err)
		}
	}

	out, err = s.DoCommand(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := structpb.NewStruct(out); err != nil {
		t.Fatalf("result is not protobuf-serializable: %v", err)
	}
	guests := out["guests"].([]any)
	if len(guests) != 2 {
		t.Fatalf("expected only this event's 2 guests, got %v", guests)
	}
	ada, bob := guests[0].(map[string]any), guests[1].(map[string]any)
	if ada["name"] != "Ada" || ada["event_id"] != float64(e.ID) || ada["extra"].(map[string]any)["tshirt"] != "L" || ada["checked_in_at"] != nil {
		t.Errorf("unexpected first guest: %v", ada)
	}
	if bob["name"] != "bob" || bob["email"] != email {
		t.Errorf("unexpected second guest: %v", bob)
	}

	for _, id := range []any{nil, "1", 1.5} {
		if _, err := s.DoCommand(ctx, map[string]any{"command": "get_event_guests", "event_id": id}); err == nil {
			t.Errorf("expected error for event_id %#v", id)
		}
	}
	if _, err := s.DoCommand(ctx, map[string]any{"command": "get_event_guests", "event_id": float64(999)}); err == nil {
		t.Error("expected error for missing event")
	}
}

func TestCreateEvent(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	s := &server{store: st}

	icon := []byte("\x89PNG\r\n\x1a\n\x00")
	out, err := s.DoCommand(ctx, map[string]any{
		"command":       "create_event",
		"name":          "Launch",
		"starts_at":     "2026-11-14T18:30:00.000Z", // what JS Date.toISOString() produces
		"contact":       "U1",
		"primary_color": "#FFAA00",
		"icon":          base64.StdEncoding.EncodeToString(icon),
		"guests": []any{
			map[string]any{"name": "Ada", "email": "ada@example.com"},
			map[string]any{"name": "Bob", "email": nil},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := structpb.NewStruct(out); err != nil {
		t.Fatalf("result is not protobuf-serializable: %v", err)
	}
	event := out["event"].(map[string]any)
	if event["name"] != "Launch" || event["starts_at"] != "2026-11-14T18:30:00Z" || event["is_public"] != true || event["primary_color"] != "#ffaa00" {
		t.Errorf("unexpected event: %v", event)
	}
	id := int64(event["id"].(float64))
	stored, err := st.GetEvent(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored.Icon, icon) {
		t.Errorf("icon not decoded from base64: got %q", stored.Icon)
	}
	guests, err := st.ListGuests(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(guests) != 2 || guests[0].Name != "Ada" || *guests[0].Email != "ada@example.com" || guests[1].Email != nil {
		t.Errorf("unexpected guests: %+v", guests)
	}
	if len(out["guests"].([]any)) != 2 {
		t.Errorf("expected 2 guests in response, got %v", out["guests"])
	}

	out, err = s.DoCommand(ctx, map[string]any{
		"command": "create_event", "name": "Private", "starts_at": "2026-11-14T18:30:00Z", "contact": "U1", "is_public": false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["event"].(map[string]any)["is_public"] != false || len(out["guests"].([]any)) != 0 {
		t.Errorf("expected private event with no guests, got %v", out)
	}

	before, err := st.ListEvents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for name, cmd := range map[string]map[string]any{
		"bad guest":             {"name": "x", "starts_at": "2026-11-14T18:30:00Z", "contact": "U1", "guests": []any{map[string]any{"name": "ok"}, map[string]any{"name": " "}}},
		"bad time":              {"name": "x", "starts_at": "tomorrow", "contact": "U1"},
		"missing name":          {"starts_at": "2026-11-14T18:30:00Z", "contact": "U1"},
		"bad icon":              {"name": "x", "starts_at": "2026-11-14T18:30:00Z", "contact": "U1", "icon": "not base64!"},
		"non-boolean is_public": {"name": "x", "starts_at": "2026-11-14T18:30:00Z", "contact": "U1", "is_public": "yes"},
	} {
		cmd["command"] = "create_event"
		if _, err := s.DoCommand(ctx, cmd); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	after, err := st.ListEvents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Errorf("failed creates should save nothing; events went from %d to %d", len(before), len(after))
	}
}

func TestCheckInGuestCommand(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	s := &server{store: st}

	e, err := st.CreateEvent(ctx, Event{Name: "Launch", StartsAt: time.Now(), Contact: "U1"})
	if err != nil {
		t.Fatal(err)
	}
	g, err := st.AddGuest(ctx, Guest{EventID: e.ID, Name: "Ada"})
	if err != nil {
		t.Fatal(err)
	}

	out, err := s.DoCommand(ctx, map[string]any{"command": "check_in_guest", "guest_id": float64(g.ID)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := structpb.NewStruct(out); err != nil {
		t.Fatalf("result is not protobuf-serializable: %v", err)
	}
	checkedIn, ok := out["guest"].(map[string]any)["checked_in_at"].(string)
	if !ok || checkedIn == "" {
		t.Fatalf("expected checked_in_at in response, got %v", out["guest"])
	}
	stored, err := st.GetGuest(ctx, g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.CheckedInAt == nil {
		t.Fatal("expected guest to be checked in")
	}

	// Retrying (e.g. after a failed name tag) succeeds and keeps the original time.
	out, err = s.DoCommand(ctx, map[string]any{"command": "check_in_guest", "guest_id": float64(g.ID)})
	if err != nil {
		t.Fatal(err)
	}
	if again := out["guest"].(map[string]any)["checked_in_at"]; again != checkedIn {
		t.Errorf("expected check-in time %s kept, got %v", checkedIn, again)
	}

	for _, id := range []any{nil, "1", 1.5} {
		if _, err := s.DoCommand(ctx, map[string]any{"command": "check_in_guest", "guest_id": id}); err == nil {
			t.Errorf("expected error for guest_id %#v", id)
		}
	}
	if _, err := s.DoCommand(ctx, map[string]any{"command": "check_in_guest", "guest_id": float64(999)}); err == nil || !strings.Contains(err.Error(), "guest 999 not found") {
		t.Errorf("expected not-found error, got %v", err)
	}
}

func TestUpdateGuestCommand(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	s := &server{store: st}

	e, err := st.CreateEvent(ctx, Event{Name: "Launch", StartsAt: time.Now(), Contact: "U1"})
	if err != nil {
		t.Fatal(err)
	}
	g, err := st.AddGuest(ctx, Guest{EventID: e.ID, Name: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CheckInGuest(ctx, g.ID); err != nil {
		t.Fatal(err)
	}

	out, err := s.DoCommand(ctx, map[string]any{
		"command":  "update_guest",
		"guest_id": float64(g.ID),
		"name":     " Ada Lovelace ",
		"email":    "ada@example.com",
		"extra":    map[string]any{"shirt": "M", "vegetarian": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := structpb.NewStruct(out); err != nil {
		t.Fatalf("result is not protobuf-serializable: %v", err)
	}
	stored, err := st.GetGuest(ctx, g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Name != "Ada Lovelace" || stored.Email == nil || *stored.Email != "ada@example.com" ||
		stored.Extra["shirt"] != "M" || stored.Extra["vegetarian"] != true {
		t.Errorf("unexpected guest after update: %+v", stored)
	}
	if stored.EventID != e.ID || stored.CheckedInAt == nil {
		t.Errorf("update should keep event and check-in, got %+v", stored)
	}

	// Null email and extra clear them.
	if _, err := s.DoCommand(ctx, map[string]any{
		"command": "update_guest", "guest_id": float64(g.ID), "name": "Ada", "email": nil, "extra": nil,
	}); err != nil {
		t.Fatal(err)
	}
	if stored, err = st.GetGuest(ctx, g.ID); err != nil {
		t.Fatal(err)
	}
	if stored.Email != nil || stored.Extra != nil {
		t.Errorf("expected email and extra cleared, got %+v", stored)
	}

	for name, cmd := range map[string]map[string]any{
		"blank name":       {"guest_id": float64(g.ID), "name": " "},
		"non-object extra": {"guest_id": float64(g.ID), "name": "Ada", "extra": []any{"x"}},
		"missing guest":    {"guest_id": float64(999), "name": "Ada"},
		"bad id":           {"guest_id": "1", "name": "Ada"},
	} {
		cmd["command"] = "update_guest"
		if _, err := s.DoCommand(ctx, cmd); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestUpdateEventCommand(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	s := &server{store: st}

	color := "#112233"
	e, err := st.CreateEvent(ctx, Event{Name: "Launch", StartsAt: time.Now(), Contact: "U1", IsPublic: true, PrimaryColor: &color, Icon: []byte("old")})
	if err != nil {
		t.Fatal(err)
	}
	g, err := st.AddGuest(ctx, Guest{EventID: e.ID, Name: "Ada"})
	if err != nil {
		t.Fatal(err)
	}

	icon := []byte("new icon")
	out, err := s.DoCommand(ctx, map[string]any{
		"command":       "update_event",
		"id":            float64(e.ID),
		"name":          "Relaunch",
		"starts_at":     "2026-12-01T17:00:00.000Z",
		"contact":       "U2",
		"is_public":     false,
		"primary_color": "#ABCDEF",
		"icon":          base64.StdEncoding.EncodeToString(icon),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := structpb.NewStruct(out); err != nil {
		t.Fatalf("result is not protobuf-serializable: %v", err)
	}
	stored, err := st.GetEvent(ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Name != "Relaunch" || stored.Contact != "U2" || stored.IsPublic ||
		stored.StartsAt.Format(time.RFC3339) != "2026-12-01T17:00:00Z" ||
		stored.PrimaryColor == nil || *stored.PrimaryColor != "#abcdef" || !bytes.Equal(stored.Icon, icon) {
		t.Errorf("unexpected event after update: %+v", stored)
	}
	if _, err := st.GetGuest(ctx, g.ID); err != nil {
		t.Errorf("update should keep guests: %v", err)
	}

	// Null color and icon remove them.
	if _, err := s.DoCommand(ctx, map[string]any{
		"command": "update_event", "id": float64(e.ID), "name": "Relaunch", "starts_at": "2026-12-01T17:00:00Z",
		"contact": "U2", "is_public": true, "primary_color": nil, "icon": nil,
	}); err != nil {
		t.Fatal(err)
	}
	if stored, err = st.GetEvent(ctx, e.ID); err != nil {
		t.Fatal(err)
	}
	if stored.PrimaryColor != nil || stored.Icon != nil || !stored.IsPublic {
		t.Errorf("expected color and icon removed and event public, got %+v", stored)
	}

	valid := func() map[string]any {
		return map[string]any{"command": "update_event", "id": float64(e.ID), "name": "x", "starts_at": "2026-12-01T17:00:00Z", "contact": "U1", "is_public": true}
	}
	for name, change := range map[string]func(map[string]any){
		"missing is_public": func(c map[string]any) { delete(c, "is_public") },
		"blank name":        func(c map[string]any) { c["name"] = " " },
		"bad time":          func(c map[string]any) { c["starts_at"] = "soon" },
		"bad color":         func(c map[string]any) { c["primary_color"] = "red" },
		"bad id":            func(c map[string]any) { c["id"] = "1" },
		"missing event":     func(c map[string]any) { c["id"] = float64(999) },
	} {
		cmd := valid()
		change(cmd)
		if _, err := s.DoCommand(ctx, cmd); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestUpdateEventGuests(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	s := &server{store: st}

	e, err := st.CreateEvent(ctx, Event{Name: "Launch", StartsAt: time.Now(), Contact: "U1", IsPublic: true})
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.CreateEvent(ctx, Event{Name: "Other", StartsAt: time.Now(), Contact: "U1", IsPublic: true})
	if err != nil {
		t.Fatal(err)
	}
	ada, err := st.AddGuest(ctx, Guest{EventID: e.ID, Name: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	bob, err := st.AddGuest(ctx, Guest{EventID: e.ID, Name: "Bob"})
	if err != nil {
		t.Fatal(err)
	}
	stranger, err := st.AddGuest(ctx, Guest{EventID: other.ID, Name: "Stranger"})
	if err != nil {
		t.Fatal(err)
	}

	base := func() map[string]any {
		return map[string]any{"command": "update_event", "id": float64(e.ID), "name": "Launch", "starts_at": "2026-12-01T17:00:00Z", "contact": "U1", "is_public": true}
	}
	names := func() []string {
		guests, err := st.ListGuests(ctx, e.ID)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, g := range guests {
			out = append(out, g.Name)
		}
		return out
	}

	cmd := base()
	cmd["add_guests"] = []any{map[string]any{"name": "Cy", "email": "cy@example.com"}}
	cmd["remove_guest_ids"] = []any{float64(ada.ID)}
	out, err := s.DoCommand(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := structpb.NewStruct(out); err != nil {
		t.Fatalf("result is not protobuf-serializable: %v", err)
	}
	if added := out["added_guests"].([]any); len(added) != 1 || added[0].(map[string]any)["name"] != "Cy" {
		t.Errorf("unexpected added_guests: %v", out["added_guests"])
	}
	if got := names(); !slices.Equal(got, []string{"Bob", "Cy"}) {
		t.Errorf("expected [Bob Cy], got %v", got)
	}

	// Any bad guest change rolls back the whole update, including the event details.
	for name, change := range map[string]func(map[string]any){
		"guest from another event": func(c map[string]any) { c["remove_guest_ids"] = []any{float64(bob.ID), float64(stranger.ID)} },
		"missing guest":            func(c map[string]any) { c["remove_guest_ids"] = []any{float64(999)} },
		"blank new guest": func(c map[string]any) {
			c["add_guests"] = []any{map[string]any{"name": "Dee"}, map[string]any{"name": " "}}
		},
	} {
		cmd := base()
		cmd["name"] = "Renamed"
		change(cmd)
		if _, err := s.DoCommand(ctx, cmd); err == nil {
			t.Errorf("%s: expected error", name)
		}
		if got := names(); !slices.Equal(got, []string{"Bob", "Cy"}) {
			t.Errorf("%s: guests should be unchanged, got %v", name, got)
		}
		if stored, _ := st.GetEvent(ctx, e.ID); stored.Name != "Launch" {
			t.Errorf("%s: event should be unchanged, got name %q", name, stored.Name)
		}
	}
	if _, err := st.GetGuest(ctx, stranger.ID); err != nil {
		t.Errorf("other event's guest should be untouched: %v", err)
	}
}
