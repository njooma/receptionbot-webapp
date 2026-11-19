package receptionbotweb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when an event or guest with the requested ID does not exist.
var ErrNotFound = errors.New("not found")

// Timestamps are stored as UTC RFC 3339 text at second precision so they sort lexically.
const dbTimeFormat = "2006-01-02T15:04:05Z"

var hexColorRe = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// migrations are applied in order; PRAGMA user_version records how many have run.
// Append new migrations, never edit existing ones.
var migrations = []string{
	`CREATE TABLE events (
		id            INTEGER PRIMARY KEY,
		name          TEXT    NOT NULL,
		starts_at     TEXT    NOT NULL,
		contact       TEXT    NOT NULL,
		is_public     INTEGER NOT NULL DEFAULT 1 CHECK (is_public IN (0, 1)),
		primary_color TEXT    CHECK (primary_color IS NULL OR primary_color GLOB '#[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]'),
		icon          BLOB,
		created_at    TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
		modified_at   TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
	);
	CREATE TABLE guests (
		id            INTEGER PRIMARY KEY,
		event_id      INTEGER NOT NULL REFERENCES events(id) ON DELETE CASCADE,
		name          TEXT    NOT NULL,
		email         TEXT,
		extra         TEXT    CHECK (extra IS NULL OR (json_valid(extra) AND json_type(extra) = 'object')),
		checked_in_at TEXT,
		created_at    TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
		modified_at   TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
	);
	CREATE INDEX guests_event_id ON guests(event_id);`,
}

// Event is a scheduled event that guests can be pre-registered for.
type Event struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// StartsAt is always stored and returned in UTC, truncated to the second.
	StartsAt time.Time `json:"starts_at"`
	// Contact is the Slack user ID of the event's point of contact.
	Contact  string `json:"contact"`
	IsPublic bool   `json:"is_public"`
	// PrimaryColor is an optional "#rrggbb" hex color, normalized to lowercase.
	PrimaryColor *string `json:"primary_color"`
	// Icon holds the raw bytes of an optional image file; JSON encodes it as a base64 string.
	Icon       []byte    `json:"icon"`
	CreatedAt  time.Time `json:"created_at"`
	ModifiedAt time.Time `json:"modified_at"`
}

// Guest is a person pre-registered for an event.
type Guest struct {
	ID      int64   `json:"id"`
	EventID int64   `json:"event_id"`
	Name    string  `json:"name"`
	Email   *string `json:"email"`
	// Extra holds event-specific details (t-shirt size, dietary restrictions, ...).
	Extra map[string]any `json:"extra"`
	// CheckedInAt is nil until the guest checks in.
	CheckedInAt *time.Time `json:"checked_in_at"`
	CreatedAt   time.Time  `json:"created_at"`
	ModifiedAt  time.Time  `json:"modified_at"`
}

type store struct {
	db *sql.DB
}

// openStore opens (creating if needed) the SQLite database at path and applies pending migrations.
func openStore(ctx context.Context, path string) (*store, error) {
	// Pragmas in the DSN apply to every pooled connection; foreign keys are off by default in SQLite.
	q := url.Values{"_pragma": {"foreign_keys(1)", "journal_mode(WAL)", "busy_timeout(5000)"}}
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	s := &store{db: db}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *store) Close() error {
	return s.db.Close()
}

func (s *store) migrate(ctx context.Context) error {
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("reading schema version: %w", err)
	}
	if version > len(migrations) {
		return fmt.Errorf("database schema version %d is newer than this module supports (%d)", version, len(migrations))
	}
	for i := version; i < len(migrations); i++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("applying migration %d: %w", i+1, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func now() string {
	return time.Now().UTC().Format(dbTimeFormat)
}

func parseDBTime(s string) (time.Time, error) {
	return time.Parse(dbTimeFormat, s)
}

// maxIconBytes keeps icons small enough that listing events stays well under gRPC's 4 MiB message limit.
const maxIconBytes = 256 << 10

// validateEvent checks required fields and normalizes the primary color and icon in place.
func validateEvent(e *Event) error {
	e.Name = strings.TrimSpace(e.Name)
	e.Contact = strings.TrimSpace(e.Contact)
	if e.Name == "" {
		return errors.New("event name is required")
	}
	if e.Contact == "" {
		return errors.New("event contact is required")
	}
	if e.StartsAt.IsZero() {
		return errors.New("event start time is required")
	}
	if e.PrimaryColor != nil {
		c := strings.ToLower(strings.TrimSpace(*e.PrimaryColor))
		if c == "" {
			e.PrimaryColor = nil
		} else if !hexColorRe.MatchString(c) {
			return fmt.Errorf("invalid primary color %q: must be #rrggbb", *e.PrimaryColor)
		} else {
			e.PrimaryColor = &c
		}
	}
	if len(e.Icon) == 0 {
		e.Icon = nil
	} else if len(e.Icon) > maxIconBytes {
		return fmt.Errorf("event icon is %d bytes; the limit is %d", len(e.Icon), maxIconBytes)
	}
	return nil
}

// iconParam stores an absent icon as NULL rather than an empty blob.
func iconParam(icon []byte) any {
	if icon == nil {
		return nil
	}
	return icon
}

const eventColumns = "id, name, starts_at, contact, is_public, primary_color, icon, created_at, modified_at"

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEvent(row rowScanner) (Event, error) {
	var (
		e                               Event
		startsAt, createdAt, modifiedAt string
		color                           sql.NullString
	)
	if err := row.Scan(&e.ID, &e.Name, &startsAt, &e.Contact, &e.IsPublic, &color, &e.Icon, &createdAt, &modifiedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Event{}, ErrNotFound
		}
		return Event{}, err
	}
	if color.Valid {
		e.PrimaryColor = &color.String
	}
	var err error
	if e.StartsAt, err = parseDBTime(startsAt); err != nil {
		return Event{}, err
	}
	if e.CreatedAt, err = parseDBTime(createdAt); err != nil {
		return Event{}, err
	}
	if e.ModifiedAt, err = parseDBTime(modifiedAt); err != nil {
		return Event{}, err
	}
	return e, nil
}

// CreateEvent inserts e (ignoring its ID and timestamps) and returns the stored event.
func (s *store) CreateEvent(ctx context.Context, e Event) (Event, error) {
	return createEvent(ctx, s.db, e)
}

// CreateEventWithGuests creates an event and registers guests for it atomically: if any guest is
// invalid, nothing is saved. Each guest's EventID is set to the new event's.
func (s *store) CreateEventWithGuests(ctx context.Context, e Event, guests []Guest) (Event, []Guest, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Event{}, nil, err
	}
	defer func() { _ = tx.Rollback() }() // no-op after Commit

	event, err := createEvent(ctx, tx, e)
	if err != nil {
		return Event{}, nil, err
	}
	added := make([]Guest, 0, len(guests))
	for i, g := range guests {
		g.EventID = event.ID
		guest, err := addGuest(ctx, tx, g)
		if err != nil {
			return Event{}, nil, fmt.Errorf("guest %d (%q): %w", i+1, g.Name, err)
		}
		added = append(added, guest)
	}
	if err := tx.Commit(); err != nil {
		return Event{}, nil, err
	}
	return event, added, nil
}

// querier is satisfied by both *sql.DB and *sql.Tx.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func createEvent(ctx context.Context, q querier, e Event) (Event, error) {
	if err := validateEvent(&e); err != nil {
		return Event{}, err
	}
	ts := now()
	row := q.QueryRowContext(ctx,
		`INSERT INTO events (name, starts_at, contact, is_public, primary_color, icon, created_at, modified_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING `+eventColumns,
		e.Name, e.StartsAt.UTC().Format(dbTimeFormat), e.Contact, e.IsPublic, e.PrimaryColor, iconParam(e.Icon), ts, ts)
	return scanEvent(row)
}

func (s *store) GetEvent(ctx context.Context, id int64) (Event, error) {
	return scanEvent(s.db.QueryRowContext(ctx, `SELECT `+eventColumns+` FROM events WHERE id = ?`, id))
}

// ListEvents returns all events ordered by start time.
func (s *store) ListEvents(ctx context.Context) ([]Event, error) {
	return s.FilterEvents(ctx, EventFilter{})
}

// EventFilter selects events for FilterEvents. Nil fields are ignored and set fields are ANDed together.
// Time ranges are half-open: From is inclusive and Before is exclusive.
type EventFilter struct {
	ID *int64
	// NameContains matches a case-insensitive substring of the name.
	NameContains *string
	StartsFrom   *time.Time
	StartsBefore *time.Time
	Contact      *string
	IsPublic     *bool
	// PrimaryColor matches exactly; an empty string matches events with no color.
	PrimaryColor   *string
	CreatedFrom    *time.Time
	CreatedBefore  *time.Time
	ModifiedFrom   *time.Time
	ModifiedBefore *time.Time
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// FilterEvents returns the events matching f, ordered by start time.
func (s *store) FilterEvents(ctx context.Context, f EventFilter) ([]Event, error) {
	var (
		where []string
		args  []any
	)
	add := func(cond string, arg any) {
		where = append(where, cond)
		args = append(args, arg)
	}
	addTime := func(cond string, t *time.Time) {
		if t != nil {
			add(cond, t.UTC().Format(dbTimeFormat))
		}
	}

	if f.ID != nil {
		add("id = ?", *f.ID)
	}
	if f.NameContains != nil {
		add(`name LIKE ? ESCAPE '\'`, "%"+likeEscaper.Replace(*f.NameContains)+"%")
	}
	addTime("starts_at >= ?", f.StartsFrom)
	addTime("starts_at < ?", f.StartsBefore)
	if f.Contact != nil {
		add("contact = ?", *f.Contact)
	}
	if f.IsPublic != nil {
		add("is_public = ?", *f.IsPublic)
	}
	if f.PrimaryColor != nil {
		if c := strings.ToLower(strings.TrimSpace(*f.PrimaryColor)); c == "" {
			where = append(where, "primary_color IS NULL")
		} else {
			add("primary_color = ?", c)
		}
	}
	addTime("created_at >= ?", f.CreatedFrom)
	addTime("created_at < ?", f.CreatedBefore)
	addTime("modified_at >= ?", f.ModifiedFrom)
	addTime("modified_at < ?", f.ModifiedBefore)

	query := `SELECT ` + eventColumns + ` FROM events`
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, " AND ")
	}
	query += ` ORDER BY starts_at, id`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	events := []Event{}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

// UpdateEvent replaces the editable fields of the event with e.ID and returns the stored event.
func (s *store) UpdateEvent(ctx context.Context, e Event) (Event, error) {
	return updateEvent(ctx, s.db, e)
}

// UpdateEventWithGuests updates the event with e.ID, registers addGuests for it, and removes the
// guests in removeGuestIDs, atomically: if anything fails, nothing is saved. Each removed guest must
// belong to this event. Returns the stored event and the added guests.
func (s *store) UpdateEventWithGuests(ctx context.Context, e Event, addGuests []Guest, removeGuestIDs []int64) (Event, []Guest, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Event{}, nil, err
	}
	defer func() { _ = tx.Rollback() }() // no-op after Commit

	event, err := updateEvent(ctx, tx, e)
	if err != nil {
		return Event{}, nil, err
	}
	for _, id := range removeGuestIDs {
		res, err := tx.ExecContext(ctx, `DELETE FROM guests WHERE id = ? AND event_id = ?`, id, event.ID)
		if err != nil {
			return Event{}, nil, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return Event{}, nil, err
		}
		if n == 0 {
			return Event{}, nil, fmt.Errorf("guest %d is not registered for event %d", id, event.ID)
		}
	}
	added := make([]Guest, 0, len(addGuests))
	for i, g := range addGuests {
		g.EventID = event.ID
		guest, err := addGuest(ctx, tx, g)
		if err != nil {
			return Event{}, nil, fmt.Errorf("new guest %d (%q): %w", i+1, g.Name, err)
		}
		added = append(added, guest)
	}
	if err := tx.Commit(); err != nil {
		return Event{}, nil, err
	}
	return event, added, nil
}

func updateEvent(ctx context.Context, q querier, e Event) (Event, error) {
	if err := validateEvent(&e); err != nil {
		return Event{}, err
	}
	row := q.QueryRowContext(ctx,
		`UPDATE events SET name = ?, starts_at = ?, contact = ?, is_public = ?, primary_color = ?, icon = ?, modified_at = ?
		 WHERE id = ? RETURNING `+eventColumns,
		e.Name, e.StartsAt.UTC().Format(dbTimeFormat), e.Contact, e.IsPublic, e.PrimaryColor, iconParam(e.Icon), now(), e.ID)
	return scanEvent(row)
}

// DeleteEvent removes an event and, via ON DELETE CASCADE, all of its guests.
func (s *store) DeleteEvent(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "events", id)
}

func (s *store) deleteByID(ctx context.Context, table string, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// validateGuest checks required fields and normalizes empty optionals to nil in place.
func validateGuest(g *Guest) error {
	g.Name = strings.TrimSpace(g.Name)
	if g.Name == "" {
		return errors.New("guest name is required")
	}
	if g.EventID == 0 {
		return errors.New("guest event is required")
	}
	if g.Email != nil {
		email := strings.TrimSpace(*g.Email)
		if email == "" {
			g.Email = nil
		} else {
			g.Email = &email
		}
	}
	return nil
}

func encodeExtra(extra map[string]any) (*string, error) {
	if len(extra) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(extra)
	if err != nil {
		return nil, fmt.Errorf("encoding guest extra: %w", err)
	}
	str := string(b)
	return &str, nil
}

const guestColumns = "id, event_id, name, email, extra, checked_in_at, created_at, modified_at"

func scanGuest(row rowScanner) (Guest, error) {
	var (
		g                     Guest
		email, extra          sql.NullString
		checkedInAt           sql.NullString
		createdAt, modifiedAt string
	)
	if err := row.Scan(&g.ID, &g.EventID, &g.Name, &email, &extra, &checkedInAt, &createdAt, &modifiedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Guest{}, ErrNotFound
		}
		return Guest{}, err
	}
	if email.Valid {
		g.Email = &email.String
	}
	if extra.Valid {
		if err := json.Unmarshal([]byte(extra.String), &g.Extra); err != nil {
			return Guest{}, fmt.Errorf("decoding extra for guest %d: %w", g.ID, err)
		}
	}
	if checkedInAt.Valid {
		t, err := parseDBTime(checkedInAt.String)
		if err != nil {
			return Guest{}, err
		}
		g.CheckedInAt = &t
	}
	var err error
	if g.CreatedAt, err = parseDBTime(createdAt); err != nil {
		return Guest{}, err
	}
	if g.ModifiedAt, err = parseDBTime(modifiedAt); err != nil {
		return Guest{}, err
	}
	return g, nil
}

// AddGuest registers g for g.EventID (ignoring its ID, timestamps, and check-in) and returns the stored guest.
func (s *store) AddGuest(ctx context.Context, g Guest) (Guest, error) {
	return addGuest(ctx, s.db, g)
}

func addGuest(ctx context.Context, q querier, g Guest) (Guest, error) {
	if err := validateGuest(&g); err != nil {
		return Guest{}, err
	}
	extra, err := encodeExtra(g.Extra)
	if err != nil {
		return Guest{}, err
	}
	ts := now()
	row := q.QueryRowContext(ctx,
		`INSERT INTO guests (event_id, name, email, extra, created_at, modified_at)
		 VALUES (?, ?, ?, ?, ?, ?) RETURNING `+guestColumns,
		g.EventID, g.Name, g.Email, extra, ts, ts)
	return scanGuest(row)
}

func (s *store) GetGuest(ctx context.Context, id int64) (Guest, error) {
	return scanGuest(s.db.QueryRowContext(ctx, `SELECT `+guestColumns+` FROM guests WHERE id = ?`, id))
}

// ListGuests returns the guests registered for an event, ordered by name.
func (s *store) ListGuests(ctx context.Context, eventID int64) ([]Guest, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+guestColumns+` FROM guests WHERE event_id = ? ORDER BY name COLLATE NOCASE, id`, eventID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	guests := []Guest{}
	for rows.Next() {
		g, err := scanGuest(rows)
		if err != nil {
			return nil, err
		}
		guests = append(guests, g)
	}
	return guests, rows.Err()
}

// UpdateGuest replaces the editable fields of the guest with g.ID (including its event) and returns the stored guest.
// Check-in state is left untouched so a stale edit can't undo a check-in; use CheckInGuest/UndoCheckInGuest.
func (s *store) UpdateGuest(ctx context.Context, g Guest) (Guest, error) {
	if err := validateGuest(&g); err != nil {
		return Guest{}, err
	}
	extra, err := encodeExtra(g.Extra)
	if err != nil {
		return Guest{}, err
	}
	row := s.db.QueryRowContext(ctx,
		`UPDATE guests SET event_id = ?, name = ?, email = ?, extra = ?, modified_at = ?
		 WHERE id = ? RETURNING `+guestColumns,
		g.EventID, g.Name, g.Email, extra, now(), g.ID)
	return scanGuest(row)
}

// CheckInGuest records the guest as checked in now. Checking in again keeps the original check-in time.
func (s *store) CheckInGuest(ctx context.Context, id int64) (Guest, error) {
	ts := now()
	row := s.db.QueryRowContext(ctx,
		`UPDATE guests SET checked_in_at = COALESCE(checked_in_at, ?), modified_at = ?
		 WHERE id = ? RETURNING `+guestColumns,
		ts, ts, id)
	return scanGuest(row)
}

// UndoCheckInGuest clears the guest's check-in, e.g. after checking in the wrong person.
func (s *store) UndoCheckInGuest(ctx context.Context, id int64) (Guest, error) {
	row := s.db.QueryRowContext(ctx,
		`UPDATE guests SET checked_in_at = NULL, modified_at = ? WHERE id = ? RETURNING `+guestColumns,
		now(), id)
	return scanGuest(row)
}

func (s *store) DeleteGuest(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, "guests", id)
}
