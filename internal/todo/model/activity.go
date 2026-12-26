package model

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// Event is an event of the outbox, the queue and the activity feed: the
// envelope of docs/design/events.md.
type Event struct {
	EventID    string
	Type       string
	Version    int
	ProjectID  string
	ActorID    string
	OccurredAt time.Time
	Seq        int64
	Data       json.RawMessage // a JSON object
}

// envelopeTime is RFC 3339 in UTC with 6 fraction digits.
const envelopeTime = "2006-01-02T15:04:05.000000Z07:00"

type envelope struct {
	EventID    string          `json:"event_id"`
	Type       string          `json:"type"`
	Version    int             `json:"version"`
	ProjectID  string          `json:"project_id"`
	ActorID    string          `json:"actor_id"`
	OccurredAt string          `json:"occurred_at"`
	Seq        int64           `json:"seq"`
	Data       json.RawMessage `json:"data"`
}

// MarshalJSON writes e as the envelope.
func (e Event) MarshalJSON() ([]byte, error) {
	return json.Marshal(envelope{
		EventID: e.EventID, Type: e.Type, Version: e.Version, ProjectID: e.ProjectID, ActorID: e.ActorID,
		OccurredAt: e.OccurredAt.UTC().Format(envelopeTime), Seq: e.Seq, Data: e.Data,
	})
}

// UnmarshalJSON reads an envelope. It checks only that occurred_at is a time.
func (e *Event) UnmarshalJSON(b []byte) error {
	var v envelope
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	occurredAt, err := time.Parse(time.RFC3339Nano, v.OccurredAt)
	if err != nil {
		return fmt.Errorf("occurred_at: %w", err)
	}
	*e = Event{
		EventID: v.EventID, Type: v.Type, Version: v.Version, ProjectID: v.ProjectID, ActorID: v.ActorID,
		OccurredAt: occurredAt.UTC(), Seq: v.Seq, Data: v.Data,
	}
	return nil
}

// OutboxEvent is a row of the outbox.
type OutboxEvent struct {
	Event       Event
	Traceparent string // of the request that made the change; "" means none
	Parked      bool   // the queue will never accept it as it is
}

// OutboxStats describes the rows of the outbox that aren't sent.
type OutboxStats struct {
	Unsent       int
	OldestUnsent time.Time // zero if Unsent is 0
	Parked       int       // not part of Unsent
}

// OutboxStore reads and updates the outbox. events.Insert writes its rows.
type OutboxStore interface {
	// UnsentEvents returns up to limit unsent rows with a seq above after, in
	// seq order. Parked rows are not unsent.
	UnsentEvents(ctx context.Context, after int64, limit int) ([]OutboxEvent, error)
	// SentEvents is UnsentEvents for the rows that have been sent or parked.
	SentEvents(ctx context.Context, after int64, limit int) ([]OutboxEvent, error)
	// MarkSent sets the sent time of the row with seq. A parked row is no longer
	// parked afterwards.
	MarkSent(ctx context.Context, seq int64, now time.Time) error
	// MarkParked takes the row with seq out of the unsent rows without sending
	// it, and records the time and the reason.
	MarkParked(ctx context.Context, seq int64, reason string, now time.Time) error
	// DeleteSent deletes up to limit sent rows that were created at cutoff or
	// before, and returns how many. Unsent and parked rows are kept however old
	// they are.
	DeleteSent(ctx context.Context, cutoff time.Time, limit int) (int, error)
	// OutboxStats counts the unsent and the parked rows.
	OutboxStats(ctx context.Context) (OutboxStats, error)
}

// ActivityProjection builds the activity feed from events.
type ActivityProjection interface {
	// AddActivity adds e to the feed of its project. An event that is already
	// there, or whose project has been permanently deleted, is a no-op.
	AddActivity(ctx context.Context, e Event) error
}

// ActivityStore reads the activity feed.
type ActivityStore interface {
	// ListActivity returns up to limit+1 events of the project, newest first by
	// seq, below after if it isn't nil. It checks neither the project nor the
	// caller.
	ListActivity(ctx context.Context, projectID string, after *ActivityKey, limit int) ([]Event, error)
}

// ActivityService is the business logic of the activity feed.
type ActivityService interface {
	// ListActivity lists the feed of the project, newest first. Any member may
	// call it. A non-member, and anyone when the project is in the trash, gets
	// not_found.
	ListActivity(ctx context.Context, userID, projectID string, page PageRequest) (Page[Event], error)
}

// ActivityKey is the position of an event in the feed, which is ordered by Seq
// descending.
type ActivityKey struct {
	Seq int64
}

// The sort and endpoint names of the activity cursor, whose key is Seq and
// whose parent is the project ID.
const (
	SortActivity     = "seq_desc"
	EndpointActivity = "activity"
)
