package events

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/propagation"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
)

// Insert writes ev to the outbox in tx, which must be the transaction of the
// change that ev reports, so that both commit or neither does.
//
// It sets event_id to a new UUIDv7, created_at to ev.OccurredAt and traceparent
// to the W3C traceparent of the span in ctx, or "" if there is none. The
// database assigns seq, and sent_at is NULL. Every field of ev is required.
func Insert(ctx context.Context, tx *sql.Tx, ev Event) error {
	if ev.ProjectID == "" || ev.Type == "" || ev.ActorID == "" || ev.OccurredAt.IsZero() || ev.Data == nil {
		return errors.New("events: the project ID, type, actor ID, time and data are required")
	}
	data, err := json.Marshal(ev.Data)
	if err != nil {
		return fmt.Errorf("events: marshal the data of %s: %w", ev.Type, err)
	}
	occurredAt := sqlitex.FormatTime(ev.OccurredAt)
	payload, err := json.Marshal(Payload{ActorID: ev.ActorID, OccurredAt: occurredAt, Data: data})
	if err != nil {
		return fmt.Errorf("events: marshal the payload of %s: %w", ev.Type, err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("events: new event ID: %w", err)
	}
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO outbox (event_id, project_id, type, payload, traceparent, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		id.String(), ev.ProjectID, string(ev.Type), string(payload), carrier.Get("traceparent"), occurredAt,
	); err != nil {
		return fmt.Errorf("events: insert %s: %w", ev.Type, err)
	}
	return nil
}
