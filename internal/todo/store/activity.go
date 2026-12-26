package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/events"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

var (
	_ model.OutboxStore        = (*Store)(nil)
	_ model.ActivityProjection = (*Store)(nil)
	_ model.ActivityStore      = (*Store)(nil)
)

const (
	outboxColumns = `seq, event_id, project_id, type, payload, traceparent, parked_at IS NOT NULL`

	// unsent is the condition of the rows that the relay still has to send, the
	// same as that of idx_outbox_unsent.
	unsent = `sent_at IS NULL AND parked_at IS NULL`

	unsentEvents = `SELECT ` + outboxColumns + ` FROM outbox WHERE ` + unsent + ` AND seq > ? ORDER BY seq LIMIT ?`
	sentEvents   = `SELECT ` + outboxColumns + ` FROM outbox
		WHERE (sent_at IS NOT NULL OR parked_at IS NOT NULL) AND seq > ? ORDER BY seq LIMIT ?`
)

// UnsentEvents implements model.OutboxStore.
func (s *Store) UnsentEvents(ctx context.Context, after int64, limit int) ([]model.OutboxEvent, error) {
	rows, err := collect(ctx, s.db.Read, scanOutbox, unsentEvents, after, limit)
	if err != nil {
		return nil, fmt.Errorf("list unsent events: %w", err)
	}
	return rows, nil
}

// SentEvents implements model.OutboxStore.
func (s *Store) SentEvents(ctx context.Context, after int64, limit int) ([]model.OutboxEvent, error) {
	rows, err := collect(ctx, s.db.Read, scanOutbox, sentEvents, after, limit)
	if err != nil {
		return nil, fmt.Errorf("list sent events: %w", err)
	}
	return rows, nil
}

func scanOutbox(row scanner) (model.OutboxEvent, error) {
	var (
		e           model.OutboxEvent
		ev          = &e.Event
		payload     string
		traceparent sql.NullString
		p           events.Payload
	)
	if err := row.Scan(&ev.Seq, &ev.EventID, &ev.ProjectID, &ev.Type, &payload, &traceparent, &e.Parked); err != nil {
		return e, err
	}
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		return e, fmt.Errorf("outbox row %d: payload: %w", ev.Seq, err)
	}
	occurredAt, err := parseTime("payload.occurred_at", p.OccurredAt)
	if err != nil {
		return e, fmt.Errorf("outbox row %d: %w", ev.Seq, err)
	}
	ev.Version, ev.ActorID, ev.OccurredAt, ev.Data = events.Version, p.ActorID, occurredAt, p.Data
	e.Traceparent = traceparent.String
	return e, nil
}

// MarkSent implements model.OutboxStore.
func (s *Store) MarkSent(ctx context.Context, seq int64, now time.Time) error {
	if _, err := s.db.Write.ExecContext(ctx,
		`UPDATE outbox SET sent_at = ?, parked_at = NULL, park_reason = NULL WHERE seq = ?`,
		sqlitex.FormatTime(now), seq); err != nil {
		return fmt.Errorf("mark event %d sent: %w", seq, err)
	}
	return nil
}

// MarkParked implements model.OutboxStore.
func (s *Store) MarkParked(ctx context.Context, seq int64, reason string, now time.Time) error {
	if _, err := s.db.Write.ExecContext(ctx,
		`UPDATE outbox SET parked_at = ?, park_reason = ? WHERE seq = ?`,
		sqlitex.FormatTime(now), reason, seq); err != nil {
		return fmt.Errorf("park event %d: %w", seq, err)
	}
	return nil
}

// DeleteSent implements model.OutboxStore.
func (s *Store) DeleteSent(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	res, err := s.db.Write.ExecContext(ctx,
		`DELETE FROM outbox WHERE seq IN (
		     SELECT seq FROM outbox WHERE created_at <= ? AND sent_at IS NOT NULL LIMIT ?)`,
		sqlitex.FormatTime(cutoff), limit)
	if err != nil {
		return 0, fmt.Errorf("delete sent events: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("delete sent events: %w", err)
	}
	return int(n), nil
}

// OutboxStats implements model.OutboxStore.
func (s *Store) OutboxStats(ctx context.Context) (model.OutboxStats, error) {
	var (
		stats  model.OutboxStats
		oldest sql.NullString
	)
	err := s.db.Read.QueryRowContext(ctx,
		`SELECT count(*), min(created_at), (SELECT count(*) FROM outbox WHERE parked_at IS NOT NULL)
		 FROM outbox WHERE `+unsent).Scan(&stats.Unsent, &oldest, &stats.Parked)
	if err != nil {
		return model.OutboxStats{}, fmt.Errorf("count outbox events: %w", err)
	}
	if oldest.Valid {
		if stats.OldestUnsent, err = parseTime("created_at", oldest.String); err != nil {
			return model.OutboxStats{}, fmt.Errorf("count outbox events: %w", err)
		}
	}
	return stats, nil
}

// AddActivity implements model.ActivityProjection. The project is checked in the
// same statement, so that an event that arrives after its project was purged
// leaves no row behind.
func (s *Store) AddActivity(ctx context.Context, e model.Event) error {
	if _, err := s.db.Write.ExecContext(ctx,
		`INSERT INTO activity (event_id, project_id, seq, type, actor_id, data, occurred_at)
		 SELECT ?, ?, ?, ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM projects WHERE id = ?)
		 ON CONFLICT(event_id) DO NOTHING`,
		e.EventID, e.ProjectID, e.Seq, e.Type, e.ActorID, string(e.Data), sqlitex.FormatTime(e.OccurredAt),
		e.ProjectID); err != nil {
		return fmt.Errorf("add activity %s: %w", e.EventID, err)
	}
	return nil
}

// ListActivity implements model.ActivityStore.
func (s *Store) ListActivity(ctx context.Context, projectID string, after *model.ActivityKey, limit int) ([]model.Event, error) {
	below := int64(math.MaxInt64)
	if after != nil {
		below = after.Seq
	}
	rows, err := collect(ctx, s.db.Read, scanActivity,
		`SELECT event_id, project_id, seq, type, actor_id, data, occurred_at FROM activity
		 WHERE project_id = ? AND seq < ? ORDER BY seq DESC LIMIT ?`,
		projectID, below, limit+1)
	if err != nil {
		return nil, fmt.Errorf("list activity: %w", err)
	}
	return rows, nil
}

func scanActivity(row scanner) (model.Event, error) {
	var (
		e                model.Event
		data, occurredAt string
	)
	if err := row.Scan(&e.EventID, &e.ProjectID, &e.Seq, &e.Type, &e.ActorID, &data, &occurredAt); err != nil {
		return e, err
	}
	t, err := parseTime("occurred_at", occurredAt)
	if err != nil {
		return e, err
	}
	e.Version, e.OccurredAt, e.Data = events.Version, t, json.RawMessage(data)
	return e, nil
}
