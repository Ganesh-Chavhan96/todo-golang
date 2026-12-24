package events

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
)

func openDB(t *testing.T) *sqlitex.DB {
	t.Helper()
	db, err := sqlitex.Open(t.Context(), filepath.Join(t.TempDir(), "todo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := sqlitex.Migrate(t.Context(), db.Write, os.DirFS("../store/migrations")); err != nil {
		t.Fatal(err)
	}
	return db
}

func insert(ctx context.Context, db *sqlitex.DB, ev Event) error {
	return sqlitex.WithTx(ctx, db.Write, func(tx *sql.Tx) error { return Insert(ctx, tx, ev) })
}

func testEvent() Event {
	return Event{
		ProjectID:  "p1",
		Type:       TodoAssigned,
		ActorID:    "u1",
		OccurredAt: time.Date(2026, 12, 24, 10, 0, 0, 123456789, time.UTC),
		Data:       TodoAssignedData{TodoID: "t1", Title: "Write"},
	}
}

func count(t *testing.T, db *sqlitex.DB) int {
	t.Helper()
	var n int
	if err := db.Read.QueryRowContext(t.Context(), `SELECT count(*) FROM outbox`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestInsertWritesRow(t *testing.T) {
	db := openDB(t)
	if err := insert(t.Context(), db, testEvent()); err != nil {
		t.Fatal(err)
	}

	var (
		seq                                                      int64
		eventID, projectID, typ, payload, traceparent, createdAt string
		sentAt                                                   sql.NullString
	)
	err := db.Read.QueryRowContext(t.Context(),
		`SELECT seq, event_id, project_id, type, payload, traceparent, created_at, sent_at FROM outbox`,
	).Scan(&seq, &eventID, &projectID, &typ, &payload, &traceparent, &createdAt, &sentAt)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := uuid.Parse(eventID); err != nil || id.Version() != 7 {
		t.Errorf("event_id = %q, want a UUIDv7", eventID)
	}
	const at = "2026-12-24T10:00:00.123456Z"
	if seq != 1 || projectID != "p1" || typ != "TodoAssigned" || createdAt != at || traceparent != "" || sentAt.Valid {
		t.Errorf("row = %d %q %q %q %q %v", seq, projectID, typ, createdAt, traceparent, sentAt)
	}
	const want = `{"actor_id":"u1","occurred_at":"` + at + `",` +
		`"data":{"todo_id":"t1","title":"Write","assignee_id":null,"previous_assignee_id":null}}`
	if payload != want {
		t.Errorf("payload = %s, want %s", payload, want)
	}
	if !json.Valid([]byte(payload)) {
		t.Error("payload isn't valid JSON")
	}
}

func TestInsertTraceparent(t *testing.T) {
	db := openDB(t)
	provider := sdktrace.NewTracerProvider()
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	ctx, span := provider.Tracer("test").Start(t.Context(), "change")
	defer span.End()

	if err := insert(ctx, db, testEvent()); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := db.Read.QueryRowContext(t.Context(), `SELECT traceparent FROM outbox`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	sc := span.SpanContext()
	want := "00-" + sc.TraceID().String() + "-" + sc.SpanID().String() + "-"
	if !strings.HasPrefix(got, want) {
		t.Errorf("traceparent = %q, want prefix %q", got, want)
	}
}

func TestInsertRollsBack(t *testing.T) {
	db := openDB(t)
	fail := errors.New("the change failed")
	err := sqlitex.WithTx(t.Context(), db.Write, func(tx *sql.Tx) error {
		if err := Insert(t.Context(), tx, testEvent()); err != nil {
			return err
		}
		return fail
	})
	if !errors.Is(err, fail) {
		t.Fatalf("err = %v, want %v", err, fail)
	}
	if n := count(t, db); n != 0 {
		t.Errorf("outbox has %d rows, want 0", n)
	}
}

func TestInsertRequiresFields(t *testing.T) {
	db := openDB(t)
	for name, clear := range map[string]func(*Event){
		"project ID": func(e *Event) { e.ProjectID = "" },
		"type":       func(e *Event) { e.Type = "" },
		"actor ID":   func(e *Event) { e.ActorID = "" },
		"time":       func(e *Event) { e.OccurredAt = time.Time{} },
		"data":       func(e *Event) { e.Data = nil },
	} {
		t.Run(name, func(t *testing.T) {
			ev := testEvent()
			clear(&ev)
			if err := insert(t.Context(), db, ev); err == nil {
				t.Error("Insert succeeded")
			}
		})
	}
	if n := count(t, db); n != 0 {
		t.Errorf("outbox has %d rows, want 0", n)
	}
}
