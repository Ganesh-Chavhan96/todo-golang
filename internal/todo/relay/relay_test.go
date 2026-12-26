package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqsx"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

type row struct {
	model.OutboxEvent
	sent    bool
	created time.Time
}

type fakeStore struct{ rows []*row }

func (s *fakeStore) list(after int64, limit int, sent bool) []model.OutboxEvent {
	var out []model.OutboxEvent
	for _, r := range s.rows {
		if (r.sent || r.Parked) == sent && r.Event.Seq > after && len(out) < limit {
			out = append(out, r.OutboxEvent)
		}
	}
	return out
}

func (s *fakeStore) UnsentEvents(_ context.Context, after int64, limit int) ([]model.OutboxEvent, error) {
	return s.list(after, limit, false), nil
}

func (s *fakeStore) SentEvents(_ context.Context, after int64, limit int) ([]model.OutboxEvent, error) {
	return s.list(after, limit, true), nil
}

func (s *fakeStore) MarkSent(_ context.Context, seq int64, _ time.Time) error {
	for _, r := range s.rows {
		if r.Event.Seq == seq {
			r.sent, r.Parked = true, false
		}
	}
	return nil
}

func (s *fakeStore) MarkParked(_ context.Context, seq int64, _ string, _ time.Time) error {
	for _, r := range s.rows {
		if r.Event.Seq == seq {
			r.Parked = true
		}
	}
	return nil
}

func (s *fakeStore) DeleteSent(_ context.Context, cutoff time.Time, _ int) (int, error) {
	n := len(s.rows)
	s.rows = slices.DeleteFunc(s.rows, func(r *row) bool { return r.sent && !r.created.After(cutoff) })
	return n - len(s.rows), nil
}

func (s *fakeStore) OutboxStats(context.Context) (model.OutboxStats, error) {
	return model.OutboxStats{}, nil
}

type fakeSender struct {
	down   map[string]bool  // projects whose sends fail
	refuse map[string]error // by event ID
	sent   []sqsx.Message
}

func (s *fakeSender) Send(_ context.Context, _ string, m sqsx.Message) (string, error) {
	if s.down[m.GroupID] {
		return "", errors.New("queue down")
	}
	if err := s.refuse[m.DedupID]; err != nil {
		return "", fmt.Errorf("send: %w", err)
	}
	s.sent = append(s.sent, m)
	return "id", nil
}

func (s *fakeSender) ids() []string {
	var ids []string
	for _, m := range s.sent {
		ids = append(ids, m.DedupID)
	}
	return ids
}

var start = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func newRow(seq int64, project string, created time.Time) *row {
	return &row{created: created, OutboxEvent: model.OutboxEvent{Event: model.Event{
		EventID: "e" + strconv.FormatInt(seq, 10), ProjectID: project, Seq: seq, Version: 1,
		Type: "TodoCreated", ActorID: "u", OccurredAt: created, Data: json.RawMessage(`{}`),
	}}}
}

func newRelay(t *testing.T, store *fakeStore, sender *fakeSender, now *time.Time) *Relay {
	t.Helper()
	r, err := New(Config{Store: store, Sender: sender, QueueURL: "q", Now: func() time.Time { return *now }})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestOrderDedupAndMarkSent(t *testing.T) {
	store := &fakeStore{}
	for i := range 2*batchSize + 1 {
		store.rows = append(store.rows, newRow(int64(i+1), "p", start))
	}
	sender := &fakeSender{}
	now := start
	r := newRelay(t, store, sender, &now)

	n, err := r.RunOnce(context.Background())
	if err != nil || n != len(store.rows) {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	for i, m := range sender.sent {
		if m.GroupID != "p" || m.DedupID != "e"+strconv.Itoa(i+1) {
			t.Fatalf("message %d = %+v", i, m)
		}
	}
	var e model.Event
	if err := json.Unmarshal([]byte(sender.sent[0].Body), &e); err != nil || e.Seq != 1 || !e.OccurredAt.Equal(start) {
		t.Errorf("body = %s, %v", sender.sent[0].Body, err)
	}
	if n, err := r.RunOnce(context.Background()); err != nil || n != 0 {
		t.Errorf("second RunOnce = %d, %v", n, err)
	}
}

func TestFailureHoldsBackOneProject(t *testing.T) {
	store := &fakeStore{rows: []*row{newRow(1, "a", start), newRow(2, "b", start), newRow(3, "a", start)}}
	sender := &fakeSender{down: map[string]bool{"a": true}}
	now := start
	r := newRelay(t, store, sender, &now)
	ctx := context.Background()

	if n, err := r.RunOnce(ctx); err == nil || n != 1 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	// Within the backoff of 1 s nothing of the project is tried.
	sender.down = nil
	now = start.Add(500 * time.Millisecond)
	if n, err := r.RunOnce(ctx); err != nil || n != 0 {
		t.Errorf("during backoff = %d, %v", n, err)
	}
	now = start.Add(time.Second)
	if n, err := r.RunOnce(ctx); err != nil || n != 2 {
		t.Errorf("after backoff = %d, %v", n, err)
	}
	if got := sender.ids(); !slices.Equal(got, []string{"e2", "e1", "e3"}) {
		t.Errorf("sent %v", got)
	}
}

func TestBackoffGrows(t *testing.T) {
	for failures, want := range map[int]time.Duration{1: time.Second, 3: 4 * time.Second, 7: time.Minute, 90: time.Minute} {
		if got := delay(failures); got != want {
			t.Errorf("delay(%d) = %s, want %s", failures, got, want)
		}
	}
}

func TestRetention(t *testing.T) {
	old := newRow(1, "a", start.Add(-Retention))
	old.sent = true
	recent := newRow(2, "a", start.Add(-Retention+time.Second))
	recent.sent = true
	unsent := newRow(3, "b", start.Add(-2*Retention))
	store := &fakeStore{rows: []*row{old, recent, unsent}}
	now := start
	r := newRelay(t, store, &fakeSender{down: map[string]bool{"b": true}}, &now)

	_, _ = r.RunOnce(context.Background())
	if !slices.Equal(store.rows, []*row{recent, unsent}) {
		t.Errorf("%d rows left", len(store.rows))
	}
}

func TestReplay(t *testing.T) {
	a, b := newRow(1, "p", start), newRow(2, "p", start)
	a.sent = true
	sender := &fakeSender{}
	now := start
	r := newRelay(t, &fakeStore{rows: []*row{a, b}}, sender, &now)
	for range 2 {
		if n, err := r.Replay(context.Background()); err != nil || n != 1 {
			t.Fatalf("Replay = %d, %v", n, err)
		}
	}
	if got := sender.ids(); !slices.Equal(got, []string{"e1", "e1"}) || b.sent {
		t.Errorf("sent %v, unsent row marked %v", got, b.sent)
	}
}

type apiError struct{ code, message string }

func (e apiError) Error() string        { return e.code + ": " + e.message }
func (e apiError) ErrorCode() string    { return e.code }
func (e apiError) ErrorMessage() string { return e.message }

func TestNoncharactersAreEscaped(t *testing.T) {
	const data = "{\"title\":\"a\uFFFEb\uFFFF\"}"
	ev := newRow(1, "p", start)
	ev.Event.Data = json.RawMessage(data)
	sender := &fakeSender{}
	now := start
	if _, err := newRelay(t, &fakeStore{rows: []*row{ev}}, sender, &now).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	body := sender.sent[0].Body
	if strings.ContainsAny(body, "\uFFFE\uFFFF") {
		t.Errorf("body has a raw noncharacter: %q", body)
	}
	var e model.Event
	var got struct{ Title string }
	if err := json.Unmarshal([]byte(body), &e); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(e.Data, &got); err != nil || got.Title != "a\uFFFEb\uFFFF" {
		t.Errorf("title = %q, %v", got.Title, err)
	}
}

func TestPermanentFailureParks(t *testing.T) {
	for _, refusal := range []apiError{
		{"InvalidMessageContents", "bad character"},
		{"InvalidParameterValue", "Message must be shorter than 262144 bytes."},
		{"com.amazonaws.sqs#InvalidAttributeValue", "MessageTooLong"},
		{"com.amazonaws.sqs#InvalidAttributeValue", "InvalidMessageContents"},
	} {
		store := &fakeStore{rows: []*row{newRow(1, "a", start), newRow(2, "a", start)}}
		sender := &fakeSender{refuse: map[string]error{"e1": refusal}}
		now := start
		r := newRelay(t, store, sender, &now)
		ctx := context.Background()

		if n, err := r.RunOnce(ctx); err != nil || n != 1 || !store.rows[0].Parked {
			t.Fatalf("%s: RunOnce = %d, %v", refusal.code, n, err)
		}
		// Replay skips it while it is refused, and clears it once it is not.
		if n, err := r.Replay(ctx); err != nil || n != 1 || !store.rows[0].Parked {
			t.Fatalf("%s: Replay = %d, %v", refusal.code, n, err)
		}
		sender.refuse = nil
		if n, err := r.Replay(ctx); err != nil || n != 2 || !store.rows[0].sent || store.rows[0].Parked {
			t.Fatalf("%s: second Replay = %d, %v", refusal.code, n, err)
		}
	}
}

func TestOtherErrorsAreRetried(t *testing.T) {
	for _, err := range []error{
		errors.New("queue down"),
		apiError{"InvalidParameterValue", "MessageDeduplicationId is invalid for this queue type"},
		apiError{"AWS.SimpleQueueService.NonExistentQueue", "no queue"},
	} {
		if reason, ok := permanent(err); ok {
			t.Errorf("permanent(%v) = %s", err, reason)
		}
	}
}
