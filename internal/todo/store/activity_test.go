package store_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

func TestOutbox(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	if stats, err := f.s.OutboxStats(ctx); err != nil || stats != (model.OutboxStats{}) {
		t.Fatalf("empty OutboxStats = %+v, %v", stats, err)
	}
	f.project("p1", "owner")
	f.project("p2", "owner")

	rows, err := f.s.UnsentEvents(ctx, 0, 10)
	if err != nil || len(rows) != 2 {
		t.Fatalf("UnsentEvents = %d rows, %v", len(rows), err)
	}
	first := rows[0].Event
	if first.ProjectID != "p1" || first.Type != "ProjectCreated" || first.ActorID != "owner" ||
		first.Version != 1 || first.EventID == "" || first.OccurredAt.IsZero() || !json.Valid(first.Data) {
		t.Errorf("first row = %+v", first)
	}
	if after, err := f.s.UnsentEvents(ctx, first.Seq, 10); err != nil || len(after) != 1 {
		t.Errorf("after the first = %d rows, %v", len(after), err)
	}
	stats, err := f.s.OutboxStats(ctx)
	if err != nil || stats.Unsent != 2 || !stats.OldestUnsent.Equal(first.OccurredAt) {
		t.Errorf("OutboxStats = %+v, %v", stats, err)
	}

	if err := f.s.MarkSent(ctx, first.Seq, at(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if sent, err := f.s.SentEvents(ctx, 0, 10); err != nil || len(sent) != 1 || sent[0].Event.Seq != first.Seq {
		t.Errorf("SentEvents = %+v, %v", sent, err)
	}
	if n, err := f.s.DeleteSent(ctx, first.OccurredAt.Add(-time.Microsecond), 10); err != nil || n != 0 {
		t.Errorf("DeleteSent before the row = %d, %v", n, err)
	}
	// The unsent row is older than the cutoff and stays.
	if n, err := f.s.DeleteSent(ctx, at(24*time.Hour), 10); err != nil || n != 1 {
		t.Errorf("DeleteSent = %d, %v", n, err)
	}
	if rows, err := f.s.UnsentEvents(ctx, 0, 10); err != nil || len(rows) != 1 || rows[0].Event.ProjectID != "p2" {
		t.Errorf("left = %+v, %v", rows, err)
	}

	// A parked row is no longer unsent, is replayable and is not deleted.
	unsent, err := f.s.UnsentEvents(ctx, 0, 10)
	if err != nil || len(unsent) != 1 {
		t.Fatalf("UnsentEvents = %+v, %v", unsent, err)
	}
	if err := f.s.MarkParked(ctx, unsent[0].Event.Seq, "MessageTooLong", at(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, err := f.s.DeleteSent(ctx, at(24*time.Hour), 10); err != nil || n != 0 {
		t.Errorf("DeleteSent of a parked row = %d, %v", n, err)
	}
	if left, err := f.s.UnsentEvents(ctx, 0, 10); err != nil || len(left) != 0 {
		t.Errorf("unsent after park = %+v, %v", left, err)
	}
	if parked, err := f.s.SentEvents(ctx, 0, 10); err != nil || len(parked) != 1 || !parked[0].Parked {
		t.Errorf("parked = %+v, %v", parked, err)
	}
	const columns = `SELECT coalesce(sent_at, '-') || ' ' || coalesce(park_reason, '-') || ' ' ||
		(parked_at IS NOT NULL) FROM outbox`
	if got := f.str(columns); got != "- MessageTooLong 1" {
		t.Errorf("parked row = %q", got)
	}
	// It counts as parked, not as unsent.
	if stats, err := f.s.OutboxStats(ctx); err != nil || stats != (model.OutboxStats{Parked: 1}) {
		t.Errorf("OutboxStats of a parked row = %+v, %v", stats, err)
	}

	// Once the queue has accepted it, it is a sent row like any other.
	if err := f.s.MarkSent(ctx, unsent[0].Event.Seq, at(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := f.str(columns); got != sqlitex.FormatTime(at(2*time.Hour))+" - 0" {
		t.Errorf("replayed row = %q", got)
	}
	if n, err := f.s.DeleteSent(ctx, at(24*time.Hour), 10); err != nil || n != 1 {
		t.Errorf("DeleteSent of a replayed row = %d, %v", n, err)
	}
}

func TestActivityFeed(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.project("p1", "owner")

	add := func(id, projectID string, seq int64) {
		t.Helper()
		err := f.s.AddActivity(ctx, model.Event{
			EventID: id, ProjectID: projectID, Seq: seq, Type: "TodoCreated", ActorID: "owner",
			Data: json.RawMessage(`{"title":"a"}`), OccurredAt: at(0),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// Out of order, with a duplicate and an event of a project that is gone.
	add("e2", "p1", 2)
	add("e1", "p1", 1)
	add("e3", "p1", 3)
	add("e2", "p1", 2)
	add("e4", "purged", 4)
	if got := f.str(`SELECT count(*) FROM activity`); got != "3" {
		t.Errorf("activity rows = %s, want 3", got)
	}

	page, err := f.s.ListActivity(ctx, "p1", nil, 2)
	if err != nil || len(page) != 3 || page[0].EventID != "e3" || page[1].EventID != "e2" {
		t.Fatalf("first page = %+v, %v", page, err)
	}
	if !page[0].OccurredAt.Equal(at(0)) || page[0].Version != 1 || string(page[0].Data) != `{"title":"a"}` {
		t.Errorf("event = %+v", page[0])
	}
	rest, err := f.s.ListActivity(ctx, "p1", &model.ActivityKey{Seq: 2}, 2)
	if err != nil || len(rest) != 1 || rest[0].EventID != "e1" {
		t.Errorf("second page = %+v, %v", rest, err)
	}
}
