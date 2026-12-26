package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqsx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

type fakeQueue struct {
	msgs    []sqsx.Received
	deleted []string
	delayed map[string]time.Duration
}

func (q *fakeQueue) Receive(ctx context.Context, _ string, _ int32, _ time.Duration) ([]sqsx.Received, error) {
	msgs := q.msgs
	q.msgs = nil
	for i := range msgs {
		msgs[i].Ctx = ctx
	}
	return msgs, nil
}

func (q *fakeQueue) Delete(ctx context.Context, _, handle string) error {
	q.deleted = append(q.deleted, handle)
	return ctx.Err()
}

func (q *fakeQueue) ChangeVisibility(_ context.Context, _, handle string, d time.Duration) error {
	q.delayed[handle] = d
	return nil
}

func (q *fakeQueue) Depth(context.Context, string) (int, error) { return 0, nil }

type fakeProjection struct {
	events map[string]model.Event
	err    error
}

func (p *fakeProjection) AddActivity(ctx context.Context, e model.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.err == nil {
		p.events[e.EventID] = e
	}
	return p.err
}

func message(t *testing.T, handle string, count int) sqsx.Received {
	t.Helper()
	body, err := json.Marshal(model.Event{
		EventID: "e1", Type: "TodoCreated", Version: 1, ProjectID: "p", ActorID: "u",
		OccurredAt: time.Unix(0, 0), Seq: 1, Data: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	return sqsx.Received{Body: string(body), ReceiptHandle: handle, ReceiveCount: count}
}

func newConsumer(t *testing.T, q *fakeQueue, p *fakeProjection) *Consumer {
	t.Helper()
	c, err := New(Config{Queue: q, QueueURL: "q", Projection: p})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestHandlesDuplicatesAndShutdown(t *testing.T) {
	q := &fakeQueue{msgs: []sqsx.Received{message(t, "r1", 1), message(t, "r2", 2)}}
	p := &fakeProjection{events: map[string]model.Event{}}
	// Messages received before the loop was canceled are still finished (#93).
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if n, err := newConsumer(t, q, p).RunOnce(ctx); err != nil || n != 2 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	if len(p.events) != 1 || !slices.Equal(q.deleted, []string{"r1", "r2"}) {
		t.Errorf("events = %d, deleted = %v", len(p.events), q.deleted)
	}
}

func TestFailureLeavesTheMessage(t *testing.T) {
	q := &fakeQueue{
		msgs: []sqsx.Received{
			{Body: "not json", ReceiptHandle: "poison", ReceiveCount: 1},
			{Body: `{"event_id":"e","occurred_at":"2026-01-01T00:00:00Z"}`, ReceiptHandle: "partial", ReceiveCount: 2},
			message(t, "db", 3),
		},
		delayed: map[string]time.Duration{},
	}
	p := &fakeProjection{events: map[string]model.Event{}, err: errors.New("database is locked")}
	if _, err := newConsumer(t, q, p).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := map[string]time.Duration{"poison": 2 * time.Second, "partial": 4 * time.Second, "db": 8 * time.Second}
	for handle, d := range want {
		if q.delayed[handle] != d {
			t.Errorf("delay of %s = %s, want %s", handle, q.delayed[handle], d)
		}
	}
	if len(q.deleted) != 0 {
		t.Errorf("deleted %v", q.deleted)
	}
}

type drainingProjection struct {
	stop  context.CancelFunc
	calls int
}

// AddActivity ends the drain while the first message is being handled.
func (p *drainingProjection) AddActivity(ctx context.Context, _ model.Event) error {
	p.calls++
	p.stop()
	<-ctx.Done()
	return ctx.Err()
}

func TestDrainIsBounded(t *testing.T) {
	q := &fakeQueue{
		msgs:    []sqsx.Received{message(t, "r1", 1), message(t, "r2", 1)},
		delayed: map[string]time.Duration{},
	}
	drain, stop := context.WithCancel(context.Background())
	p := &drainingProjection{stop: stop}
	c, err := New(Config{Queue: q, QueueURL: "q", Projection: p, Drain: drain})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if p.calls != 1 || len(q.deleted) != 0 {
		t.Errorf("handled = %d, deleted = %v", p.calls, q.deleted)
	}
}
