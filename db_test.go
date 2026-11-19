package receptionbotweb

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *store {
	t.Helper()
	s, err := openStore(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func TestStoreEvents(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	pst := time.FixedZone("PST", -8*60*60)
	e, err := s.CreateEvent(ctx, Event{
		Name:         " Launch Party ",
		StartsAt:     time.Date(2026, 11, 14, 18, 30, 0, 0, pst),
		Contact:      "U1",
		IsPublic:     true,
		PrimaryColor: new("#FFAA00"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.ID == 0 || e.Name != "Launch Party" || !e.IsPublic || *e.PrimaryColor != "#ffaa00" {
		t.Fatalf("unexpected created event: %+v", e)
	}
	if want := time.Date(2026, 11, 15, 2, 30, 0, 0, time.UTC); !e.StartsAt.Equal(want) || e.StartsAt.Location() != time.UTC {
		t.Fatalf("expected start %v in UTC, got %v", want, e.StartsAt)
	}
	if e.CreatedAt.IsZero() || !e.CreatedAt.Equal(e.ModifiedAt) {
		t.Fatalf("expected matching created/modified timestamps, got %v / %v", e.CreatedAt, e.ModifiedAt)
	}

	got, err := s.GetEvent(ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != e.Name || !got.StartsAt.Equal(e.StartsAt) || *got.PrimaryColor != "#ffaa00" {
		t.Fatalf("GetEvent mismatch: %+v vs %+v", got, e)
	}

	earlier, err := s.CreateEvent(ctx, Event{Name: "Breakfast", StartsAt: time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC), Contact: "U2"})
	if err != nil {
		t.Fatal(err)
	}
	if earlier.IsPublic || earlier.PrimaryColor != nil {
		t.Fatalf("expected private event with no color, got %+v", earlier)
	}
	events, err := s.ListEvents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].ID != earlier.ID || events[1].ID != e.ID {
		t.Fatalf("expected events ordered by start time, got %+v", events)
	}

	e.Name = "Launch Party!"
	e.PrimaryColor = new("")
	updated, err := s.UpdateEvent(ctx, e)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Launch Party!" || updated.PrimaryColor != nil || !updated.CreatedAt.Equal(e.CreatedAt) {
		t.Fatalf("unexpected updated event: %+v", updated)
	}

	if _, err := s.UpdateEvent(ctx, Event{ID: 999, Name: "x", StartsAt: time.Now(), Contact: "U1"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound updating missing event, got %v", err)
	}
	if _, err := s.GetEvent(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if err := s.DeleteEvent(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting missing event, got %v", err)
	}
}

func TestStoreEventValidation(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	start := time.Date(2026, 11, 14, 18, 0, 0, 0, time.UTC)

	for name, e := range map[string]Event{
		"missing name":    {StartsAt: start, Contact: "U1"},
		"missing contact": {Name: "x", StartsAt: start},
		"missing start":   {Name: "x", Contact: "U1"},
		"short color":     {Name: "x", StartsAt: start, Contact: "U1", PrimaryColor: new("#fff")},
		"no hash":         {Name: "x", StartsAt: start, Contact: "U1", PrimaryColor: new("ffaa00")},
		"non-hex":         {Name: "x", StartsAt: start, Contact: "U1", PrimaryColor: new("#gggggg")},
	} {
		if _, err := s.CreateEvent(ctx, e); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}

	// The schema enforces the same rules if the Go validation is bypassed.
	if _, err := s.db.ExecContext(ctx, `INSERT INTO events (name, starts_at, contact, primary_color) VALUES ('x', '2026-11-14T18:00:00Z', 'U1', 'red')`); err == nil {
		t.Error("expected CHECK constraint to reject invalid color")
	}
	var isPublic bool
	if err := s.db.QueryRowContext(ctx,
		`INSERT INTO events (name, starts_at, contact) VALUES ('x', '2026-11-14T18:00:00Z', 'U1') RETURNING is_public`,
	).Scan(&isPublic); err != nil || !isPublic {
		t.Errorf("expected is_public to default to true, got %v (err %v)", isPublic, err)
	}
}

func TestStoreGuests(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	e, err := s.CreateEvent(ctx, Event{Name: "Launch", StartsAt: time.Now(), Contact: "U1", IsPublic: true})
	if err != nil {
		t.Fatal(err)
	}

	ada, err := s.AddGuest(ctx, Guest{
		EventID: e.ID,
		Name:    "Ada",
		Email:   new(" ada@example.com "),
		Extra:   map[string]any{"tshirt": "L", "vegetarian": true, "plus_ones": 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if *ada.Email != "ada@example.com" || ada.Extra["tshirt"] != "L" || ada.Extra["vegetarian"] != true || ada.Extra["plus_ones"] != float64(2) {
		t.Fatalf("unexpected guest: %+v", ada)
	}

	got, err := s.GetGuest(ctx, ada.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Ada" || got.EventID != e.ID || got.Extra["tshirt"] != "L" {
		t.Fatalf("GetGuest mismatch: %+v", got)
	}

	// Duplicate emails within an event are allowed.
	if _, err := s.AddGuest(ctx, Guest{EventID: e.ID, Name: "ada again", Email: new("ada@example.com")}); err != nil {
		t.Fatal(err)
	}
	bob, err := s.AddGuest(ctx, Guest{EventID: e.ID, Name: "Bob", Email: new("")})
	if err != nil {
		t.Fatal(err)
	}
	if bob.Email != nil || bob.Extra != nil {
		t.Fatalf("expected empty optionals stored as NULL, got %+v", bob)
	}

	guests, err := s.ListGuests(ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(guests) != 3 || guests[0].Name != "Ada" || guests[1].Name != "ada again" || guests[2].Name != "Bob" {
		t.Fatalf("expected guests ordered case-insensitively by name, got %+v", guests)
	}

	ada.Extra = map[string]any{"diet": "vegan"}
	updated, err := s.UpdateGuest(ctx, ada)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Extra) != 1 || updated.Extra["diet"] != "vegan" {
		t.Fatalf("expected extra replaced, got %+v", updated.Extra)
	}

	if _, err := s.AddGuest(ctx, Guest{EventID: 999, Name: "Nobody"}); err == nil {
		t.Fatal("expected foreign key error adding guest to missing event")
	}
	if _, err := s.AddGuest(ctx, Guest{EventID: e.ID}); err == nil {
		t.Fatal("expected error adding guest without a name")
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO guests (event_id, name, extra) VALUES (?, 'x', '[1,2]')`, e.ID); err == nil {
		t.Fatal("expected CHECK constraint to reject non-object extra")
	}

	if err := s.DeleteGuest(ctx, bob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetGuest(ctx, bob.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}

	if err := s.DeleteEvent(ctx, e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetGuest(ctx, ada.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected guests deleted with their event, got %v", err)
	}
}

func TestStoreReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	s, err := openStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.CreateEvent(ctx, Event{Name: "Persisted", StartsAt: time.Now(), Contact: "U1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = openStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}()
	if got, err := s.GetEvent(ctx, e.ID); err != nil || got.Name != "Persisted" {
		t.Fatalf("expected event to survive reopen, got %+v (err %v)", got, err)
	}
}

func TestStoreGuestCheckIn(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	e, err := s.CreateEvent(ctx, Event{Name: "Launch", StartsAt: time.Now(), Contact: "U1"})
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.AddGuest(ctx, Guest{EventID: e.ID, Name: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	if g.CheckedInAt != nil {
		t.Fatalf("expected new guest not checked in, got %v", g.CheckedInAt)
	}

	before := time.Now().UTC().Truncate(time.Second)
	checked, err := s.CheckInGuest(ctx, g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if checked.CheckedInAt == nil || checked.CheckedInAt.Before(before) {
		t.Fatalf("expected check-in time at or after %v, got %v", before, checked.CheckedInAt)
	}

	// Re-checking in keeps the original time, and edits don't clear it. Backdate the check-in so
	// a second CheckInGuest within the same second can't pass by coincidence.
	first := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := s.db.ExecContext(ctx, `UPDATE guests SET checked_in_at = ? WHERE id = ?`, first.Format(dbTimeFormat), g.ID); err != nil {
		t.Fatal(err)
	}
	again, err := s.CheckInGuest(ctx, g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !again.CheckedInAt.Equal(first) {
		t.Fatalf("expected original check-in %v kept, got %v", first, again.CheckedInAt)
	}
	checked.CheckedInAt = nil
	checked.Name = "Ada L."
	edited, err := s.UpdateGuest(ctx, checked)
	if err != nil {
		t.Fatal(err)
	}
	if edited.CheckedInAt == nil || !edited.CheckedInAt.Equal(first) {
		t.Fatalf("expected UpdateGuest to leave check-in alone, got %v", edited.CheckedInAt)
	}

	undone, err := s.UndoCheckInGuest(ctx, g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if undone.CheckedInAt != nil {
		t.Fatalf("expected check-in cleared, got %v", undone.CheckedInAt)
	}

	if _, err := s.CheckInGuest(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound checking in missing guest, got %v", err)
	}
	if _, err := s.UndoCheckInGuest(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound undoing missing guest, got %v", err)
	}
}

func TestStoreFilterEvents(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	day := time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)
	mk := func(e Event) Event {
		t.Helper()
		created, err := s.CreateEvent(ctx, e)
		if err != nil {
			t.Fatal(err)
		}
		return created
	}
	launch := mk(Event{Name: "Launch Party", StartsAt: day.Add(18 * time.Hour), Contact: "U1", IsPublic: true, PrimaryColor: new("#ffaa00")})
	standup := mk(Event{Name: "Standup", StartsAt: day.Add(9 * time.Hour), Contact: "U2"})
	discount := mk(Event{Name: "50% off_sale", StartsAt: day.AddDate(0, 0, 1), Contact: "U1", IsPublic: true})

	ids := func(f EventFilter) []int64 {
		t.Helper()
		events, err := s.FilterEvents(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		out := []int64{}
		for _, e := range events {
			out = append(out, e.ID)
		}
		return out
	}
	boolPtr := func(b bool) *bool { return &b }
	timePtr := func(t time.Time) *time.Time { return &t }

	nextDay := day.AddDate(0, 0, 1)
	for name, tc := range map[string]struct {
		filter EventFilter
		want   []int64
	}{
		"empty filter returns all by start": {EventFilter{}, []int64{standup.ID, launch.ID, discount.ID}},
		"id":                                {EventFilter{ID: &launch.ID}, []int64{launch.ID}},
		"name substring ignores case":       {EventFilter{NameContains: new("PARTY")}, []int64{launch.ID}},
		"name wildcards are literal":        {EventFilter{NameContains: new("%")}, []int64{discount.ID}},
		"name underscore is literal":        {EventFilter{NameContains: new("f_s")}, []int64{discount.ID}},
		"start range is half-open":          {EventFilter{StartsFrom: &day, StartsBefore: &nextDay}, []int64{standup.ID, launch.ID}},
		"start range converts to UTC":       {EventFilter{StartsFrom: timePtr(day.Add(18 * time.Hour).In(time.FixedZone("PST", -8*60*60)))}, []int64{launch.ID, discount.ID}},
		"contact":                           {EventFilter{Contact: new("U1")}, []int64{launch.ID, discount.ID}},
		"private":                           {EventFilter{IsPublic: boolPtr(false)}, []int64{standup.ID}},
		"color normalized":                  {EventFilter{PrimaryColor: new("#FFAA00")}, []int64{launch.ID}},
		"empty color matches none set":      {EventFilter{PrimaryColor: new("")}, []int64{standup.ID, discount.ID}},
		"fields are ANDed":                  {EventFilter{Contact: new("U1"), StartsBefore: &nextDay}, []int64{launch.ID}},
		"created before everything":         {EventFilter{CreatedBefore: timePtr(launch.CreatedAt)}, []int64{}},
		"modified since creation":           {EventFilter{ModifiedFrom: timePtr(launch.ModifiedAt)}, []int64{standup.ID, launch.ID, discount.ID}},
	} {
		if got := ids(tc.filter); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

func TestStoreEventIcon(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	// Binary data, including NUL and non-UTF-8 bytes, must round-trip exactly.
	icon := []byte("\x89PNG\r\n\x1a\n\x00\xff\xfe")
	e, err := s.CreateEvent(ctx, Event{Name: "Launch", StartsAt: time.Now(), Contact: "U1", Icon: icon})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetEvent(ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Icon, icon) {
		t.Fatalf("icon did not round-trip: got %q", got.Icon)
	}

	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if want := `"icon":"` + base64.StdEncoding.EncodeToString(icon) + `"`; !strings.Contains(string(b), want) {
		t.Errorf("expected JSON to contain %s, got %s", want, b)
	}

	// An empty icon is stored as NULL and serialized as null.
	got.Icon = []byte{}
	updated, err := s.UpdateEvent(ctx, got)
	if err != nil {
		t.Fatal(err)
	}
	var isNull bool
	if err := s.db.QueryRowContext(ctx, `SELECT icon IS NULL FROM events WHERE id = ?`, e.ID).Scan(&isNull); err != nil || !isNull {
		t.Errorf("expected empty icon stored as NULL (err %v)", err)
	}
	if b, _ := json.Marshal(updated); !strings.Contains(string(b), `"icon":null`) {
		t.Errorf("expected null icon in JSON, got %s", b)
	}

	if _, err := s.CreateEvent(ctx, Event{Name: "Big", StartsAt: time.Now(), Contact: "U1", Icon: make([]byte, maxIconBytes+1)}); err == nil {
		t.Error("expected error for oversized icon")
	}
	if _, err := s.CreateEvent(ctx, Event{Name: "Max", StartsAt: time.Now(), Contact: "U1", Icon: make([]byte, maxIconBytes)}); err != nil {
		t.Errorf("expected icon at the size limit to be accepted, got %v", err)
	}
}
