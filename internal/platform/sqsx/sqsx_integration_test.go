//go:build integration

package sqsx

import (
	"cmp"
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	"go.opentelemetry.io/otel/baggage"
	"go.opentelemetry.io/otel/trace"
)

// The queues of deploy/compose/elasticmq.conf.
const (
	eventsQueue = "todo-events.fifo"
	deadQueue   = "todo-events-dlq.fifo"
)

// pollWait is the long poll of one Receive, and pollLimit bounds a whole wait
// for messages. The limit is above the default visibility timeout of 30 s.
const (
	pollWait  = time.Second
	pollLimit = 45 * time.Second
)

func endpoint() string {
	return cmp.Or(os.Getenv("AWS_ENDPOINT_URL_SQS"), "http://localhost:9324")
}

func newClient(t *testing.T, endpoint string) *Client {
	t.Helper()
	c, err := New(t.Context(), Options{Endpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func queueURL(t *testing.T, c *Client, name string) string {
	t.Helper()
	u, err := c.QueueURL(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func setup(t *testing.T) (*Client, string) {
	t.Helper()
	c := newClient(t, endpoint())
	return c, queueURL(t, c, eventsQueue)
}

// newGroup returns a group ID that no other test or run uses.
func newGroup() string { return "test-" + rand.Text() }

func send(ctx context.Context, t *testing.T, c *Client, queue string, m Message) {
	t.Helper()
	// A message with attributes also proves that the SDK accepts the checksum
	// that the server returns.
	id, err := c.Send(ctx, queue, m)
	if err != nil || id == "" {
		t.Fatalf("send = %q, %v", id, err)
	}
}

// message returns a message of the group with its own deduplication ID.
func message(group, body string) Message {
	return Message{GroupID: group, DedupID: rand.Text(), Body: body}
}

// poll receives once, and returns the messages of the group. Messages of other
// groups belong to other runs, so they are left alone and reappear when their
// visibility timeout ends.
func poll(t *testing.T, c *Client, queue, group string, limit int32) []Received {
	t.Helper()
	msgs, err := c.Receive(t.Context(), queue, limit, pollWait)
	if err != nil {
		t.Fatal(err)
	}
	var own []Received
	for _, m := range msgs {
		if m.GroupID == group {
			own = append(own, m)
		}
	}
	return own
}

// receive polls until n messages of the group have arrived, taking at most
// limit at a time. It deletes each one if remove is set.
func receive(t *testing.T, c *Client, queue, group string, n int, limit int32, remove bool) []Received {
	t.Helper()
	var got []Received
	for deadline := time.Now().Add(pollLimit); len(got) < n; {
		if time.Now().After(deadline) {
			t.Fatalf("got %d of %d messages of %s within %s", len(got), n, group, pollLimit)
		}
		for _, m := range poll(t, c, queue, group, limit) {
			got = append(got, m)
			if remove {
				del(t, c, queue, m)
			}
		}
	}
	return got
}

func del(t *testing.T, c *Client, queue string, m Received) {
	t.Helper()
	if err := c.Delete(t.Context(), queue, m.ReceiptHandle); err != nil {
		t.Fatal(err)
	}
}

// ElasticMQ must build queue URLs from the host and port that the client used, so
// that they work from inside Compose and Kubernetes too.
func TestQueueURL(t *testing.T) {
	base, err := url.Parse(endpoint())
	if err != nil {
		t.Fatal(err)
	}
	hosts := []string{base.Host}
	if base.Hostname() == "localhost" {
		// A second name for the same server shows that the host isn't fixed.
		hosts = append(hosts, "127.0.0.1:"+base.Port())
	}
	for _, host := range hosts {
		t.Run(host, func(t *testing.T) {
			u := *base
			u.Host = host
			got := queueURL(t, newClient(t, u.String()), eventsQueue)
			want := u.Scheme + "://" + u.Host + "/000000000000/" + eventsQueue
			if got != want {
				t.Errorf("queue url = %q, want %q", got, want)
			}
		})
	}
}

func TestPing(t *testing.T) {
	c, queue := setup(t)
	if err := c.Ping(t.Context(), queue); err != nil {
		t.Error(err)
	}
	if err := c.Ping(t.Context(), queue+"-unknown"); err == nil {
		t.Error("ping of an unknown queue succeeded")
	}
}

func TestOrderWithinGroup(t *testing.T) {
	c, queue := setup(t)
	group := newGroup()
	const count = 20
	for i := range count {
		send(t.Context(), t, c, queue, message(group, strconv.Itoa(i)))
	}
	for i, m := range receive(t, c, queue, group, count, maxReceive, true) {
		if m.Body != strconv.Itoa(i) {
			t.Errorf("message %d has body %q", i, m.Body)
		}
	}
}

func TestDeduplication(t *testing.T) {
	c, queue := setup(t)
	group := newGroup()
	first := message(group, "first")
	duplicate := first
	duplicate.Body = "duplicate"
	send(t.Context(), t, c, queue, first)
	send(t.Context(), t, c, queue, duplicate)
	// The group is ordered, so a duplicate that was kept would arrive before
	// this message.
	send(t.Context(), t, c, queue, message(group, "last"))

	got := receive(t, c, queue, group, 2, 1, true)
	if got[0].Body != "first" || got[1].Body != "last" {
		t.Errorf("bodies = %q, %q; want first, last", got[0].Body, got[1].Body)
	}
}

func TestGroupBlockedWhileInFlight(t *testing.T) {
	c, queue := setup(t)
	blocked, free := newGroup(), newGroup()
	send(t.Context(), t, c, queue, message(blocked, "a1"))
	send(t.Context(), t, c, queue, message(blocked, "a2"))
	a1 := receive(t, c, queue, blocked, 1, 1, false)[0]
	send(t.Context(), t, c, queue, message(free, "b1"))

	var gotFree bool
	for deadline := time.Now().Add(pollLimit); !gotFree; {
		if time.Now().After(deadline) {
			t.Fatal("the other group was not delivered")
		}
		msgs, err := c.Receive(t.Context(), queue, maxReceive, pollWait)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range msgs {
			switch m.GroupID {
			case blocked:
				t.Fatalf("received %q while its group was in flight", m.Body)
			case free:
				gotFree = true
				del(t, c, queue, m)
			}
		}
	}
	if msgs := poll(t, c, queue, blocked, maxReceive); len(msgs) != 0 {
		t.Fatalf("received %q while its group was in flight", msgs[0].Body)
	}

	del(t, c, queue, a1)
	if m := receive(t, c, queue, blocked, 1, 1, true)[0]; m.Body != "a2" {
		t.Errorf("body = %q, want a2", m.Body)
	}
}

func TestDeadLetterRedrive(t *testing.T) {
	c, queue := setup(t)
	dead := queueURL(t, c, deadQueue)
	group := newGroup()
	send(t.Context(), t, c, queue, message(group, "poison"))

	const maxReceiveCount = 5 // as in elasticmq.conf
	for i := 1; i <= maxReceiveCount; i++ {
		m := receive(t, c, queue, group, 1, 1, false)[0]
		if m.ReceiveCount != i {
			t.Errorf("receive count = %d, want %d", m.ReceiveCount, i)
		}
		if err := c.ChangeVisibility(t.Context(), queue, m.ReceiptHandle, 0); err != nil {
			t.Fatal(err)
		}
	}

	// The next attempt on the source queue moves the message.
	for deadline := time.Now().Add(pollLimit); ; {
		if time.Now().After(deadline) {
			t.Fatal("the message did not reach the dead-letter queue")
		}
		if msgs := poll(t, c, queue, group, maxReceive); len(msgs) != 0 {
			t.Fatalf("received a %d. time", msgs[0].ReceiveCount)
		}
		if msgs := poll(t, c, dead, group, maxReceive); len(msgs) != 0 {
			if msgs[0].Body != "poison" {
				t.Errorf("body = %q, want poison", msgs[0].Body)
			}
			del(t, c, dead, msgs[0])
			return
		}
	}
}

func TestTracePropagation(t *testing.T) {
	usePropagator(t)
	c, queue := setup(t)
	group := newGroup()
	ctx, sc := tracedContext(t)
	m := message(group, "traced")
	m.Attributes = map[string]string{"kind": "test"}
	send(ctx, t, c, queue, m)

	got := receive(t, c, queue, group, 1, 1, true)[0]
	remote := trace.SpanContextFromContext(got.Ctx)
	if remote.TraceID() != sc.TraceID() || remote.SpanID() != sc.SpanID() || !remote.IsRemote() {
		t.Errorf("span context = %+v, want %+v", remote, sc)
	}
	if v := remote.TraceState().Get("vendor"); v != "value" {
		t.Errorf("trace state vendor = %q", v)
	}
	if v := baggage.FromContext(got.Ctx).Member("tenant").Value(); v != "acme" {
		t.Errorf("baggage tenant = %q", v)
	}
	if got.Attributes["kind"] != "test" {
		t.Errorf("attributes = %v", got.Attributes)
	}
}
