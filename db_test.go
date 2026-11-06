package receptionbotweb

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *store {
	t.Helper()
	s, err := openStore(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func strPtr(s string) *string { return &s }

func TestStoreEvents(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	pst := time.FixedZone("PST", -8*60*60)
	e, err := s.CreateEvent(ctx, Event{
		Name:         " Launch Party ",
		StartsAt:     time.Date(2026, 11, 14, 18, 30, 0, 0, pst),
		Contact:      "U1",
		IsPublic:     true,
		PrimaryColor: strPtr("#FFAA00"),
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
	e.PrimaryColor = strPtr("")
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
		"short color":     {Name: "x", StartsAt: start, Contact: "U1", PrimaryColor: strPtr("#fff")},
		"no hash":         {Name: "x", StartsAt: start, Contact: "U1", PrimaryColor: strPtr("ffaa00")},
		"non-hex":         {Name: "x", StartsAt: start, Contact: "U1", PrimaryColor: strPtr("#gggggg")},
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
		Email:   strPtr(" ada@example.com "),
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
	if _, err := s.AddGuest(ctx, Guest{EventID: e.ID, Name: "ada again", Email: strPtr("ada@example.com")}); err != nil {
		t.Fatal(err)
	}
	bob, err := s.AddGuest(ctx, Guest{EventID: e.ID, Name: "Bob", Email: strPtr("")})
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
	s.Close()

	s, err = openStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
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
