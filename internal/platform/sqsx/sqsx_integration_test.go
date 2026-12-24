//go:build integration

package sqsx

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"go.opentelemetry.io/otel/baggage"
	"go.opentelemetry.io/otel/trace"
)

// The queues of deploy/compose/elasticmq.conf.
const (
	eventsQueue = "todo-events.fifo"
	deadQueue   = "todo-events-dlq.fifo"
)

// maxReceiveCount of the redrive policies, as in elasticmq.conf.
const maxReceiveCount = 5

// pollWait is the long poll of one Receive, and pollLimit bounds a whole wait
// for messages. The limit is below the default visibility timeout of 30 s, so a
// message that stays hidden by mistake fails the test.
const (
	pollWait  = time.Second
	pollLimit = 15 * time.Second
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

// newTestQueue creates a FIFO queue for one test, and deletes it when the test
// ends. A test that consumes messages needs a queue of its own: on a shared one,
// concurrent runs receive and hide each other's messages. If deadLetterURL is
// set, a message moves there after maxReceiveCount receives.
func newTestQueue(t *testing.T, c *Client, deadLetterURL string) string {
	t.Helper()
	attrs := map[string]string{
		string(types.QueueAttributeNameFifoQueue):                 "true",
		string(types.QueueAttributeNameContentBasedDeduplication): "false",
	}
	if deadLetterURL != "" {
		policy, err := json.Marshal(map[string]string{
			"deadLetterTargetArn": queueAttribute(t, c, deadLetterURL, types.QueueAttributeNameQueueArn),
			"maxReceiveCount":     strconv.Itoa(maxReceiveCount),
		})
		if err != nil {
			t.Fatal(err)
		}
		attrs[string(types.QueueAttributeNameRedrivePolicy)] = string(policy)
	}
	out, err := c.SQS().CreateQueue(t.Context(), &sqs.CreateQueueInput{
		QueueName:  aws.String("test-" + rand.Text() + ".fifo"),
		Attributes: attrs,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// The context of the test is already canceled here.
		ctx, cancel := context.WithTimeout(context.Background(), pollLimit)
		defer cancel()
		if _, err := c.SQS().DeleteQueue(ctx, &sqs.DeleteQueueInput{QueueUrl: out.QueueUrl}); err != nil {
			t.Errorf("delete test queue: %v", err)
		}
	})
	return aws.ToString(out.QueueUrl)
}

func queueAttribute(t *testing.T, c *Client, queue string, name types.QueueAttributeName) string {
	t.Helper()
	out, err := c.SQS().GetQueueAttributes(t.Context(), &sqs.GetQueueAttributesInput{
		QueueUrl:       aws.String(queue),
		AttributeNames: []types.QueueAttributeName{name},
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.Attributes[string(name)]
}

// setup returns a client and an empty queue of its own.
func setup(t *testing.T) (*Client, string) {
	t.Helper()
	c := newClient(t, endpoint())
	return c, newTestQueue(t, c, "")
}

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

func poll(t *testing.T, c *Client, queue string, limit int32) []Received {
	t.Helper()
	msgs, err := c.Receive(t.Context(), queue, limit, pollWait)
	if err != nil {
		t.Fatal(err)
	}
	return msgs
}

// receive polls until n messages have arrived, taking at most limit at a time.
// It deletes each one if remove is set.
func receive(t *testing.T, c *Client, queue string, n int, limit int32, remove bool) []Received {
	t.Helper()
	var got []Received
	for deadline := time.Now().Add(pollLimit); len(got) < n; {
		if time.Now().After(deadline) {
			t.Fatalf("got %d of %d messages within %s", len(got), n, pollLimit)
		}
		for _, m := range poll(t, c, queue, limit) {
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

// TestConfiguredQueues checks the queues of elasticmq.conf without sending or
// consuming messages, so that concurrent runs don't disturb each other.
//
// ElasticMQ must build queue URLs from the host and port that the client used, so
// that they work from inside Compose and Kubernetes too.
func TestConfiguredQueues(t *testing.T) {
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
			c := newClient(t, u.String())
			for _, name := range []string{eventsQueue, deadQueue} {
				got := queueURL(t, c, name)
				want := u.Scheme + "://" + u.Host + "/000000000000/" + name
				if got != want {
					t.Errorf("queue url = %q, want %q", got, want)
				}
			}
		})
	}

	c := newClient(t, endpoint())
	events := queueURL(t, c, eventsQueue)
	if err := c.Ping(t.Context(), events); err != nil {
		t.Error(err)
	}
	if err := c.Ping(t.Context(), events+"-unknown"); err == nil {
		t.Error("ping of an unknown queue succeeded")
	}

	var policy struct {
		DeadLetterTargetARN string      `json:"deadLetterTargetArn"`
		MaxReceiveCount     json.Number `json:"maxReceiveCount"`
	}
	raw := queueAttribute(t, c, events, types.QueueAttributeNameRedrivePolicy)
	if err := json.Unmarshal([]byte(raw), &policy); err != nil {
		t.Fatalf("redrive policy %q: %v", raw, err)
	}
	dead := queueAttribute(t, c, queueURL(t, c, deadQueue), types.QueueAttributeNameQueueArn)
	if policy.DeadLetterTargetARN != dead || policy.MaxReceiveCount.String() != strconv.Itoa(maxReceiveCount) {
		t.Errorf("redrive policy = %q, want target %q and maxReceiveCount %d", raw, dead, maxReceiveCount)
	}
}

func TestOrderWithinGroup(t *testing.T) {
	c, queue := setup(t)
	const count = 20
	for i := range count {
		send(t.Context(), t, c, queue, message("g", strconv.Itoa(i)))
	}
	for i, m := range receive(t, c, queue, count, maxReceive, true) {
		if m.Body != strconv.Itoa(i) || m.GroupID != "g" {
			t.Errorf("message %d has body %q and group %q", i, m.Body, m.GroupID)
		}
	}
}

func TestDeduplication(t *testing.T) {
	c, queue := setup(t)
	first := message("g", "first")
	duplicate := first
	duplicate.Body = "duplicate"
	send(t.Context(), t, c, queue, first)
	send(t.Context(), t, c, queue, duplicate)
	// The group is ordered, so a duplicate that was kept would arrive before
	// this message.
	send(t.Context(), t, c, queue, message("g", "last"))

	got := receive(t, c, queue, 2, 1, true)
	if got[0].Body != "first" || got[1].Body != "last" {
		t.Errorf("bodies = %q, %q; want first, last", got[0].Body, got[1].Body)
	}
}

func TestGroupBlockedWhileInFlight(t *testing.T) {
	c, queue := setup(t)
	send(t.Context(), t, c, queue, message("blocked", "a1"))
	send(t.Context(), t, c, queue, message("blocked", "a2"))
	a1 := receive(t, c, queue, 1, 1, false)[0]
	send(t.Context(), t, c, queue, message("free", "b1"))

	// a2 is older than b1, but only b1 may be delivered.
	if m := receive(t, c, queue, 1, maxReceive, true)[0]; m.Body != "b1" {
		t.Fatalf("received %q while its group was in flight", m.Body)
	}
	if msgs := poll(t, c, queue, maxReceive); len(msgs) != 0 {
		t.Fatalf("received %q while its group was in flight", msgs[0].Body)
	}

	del(t, c, queue, a1)
	if m := receive(t, c, queue, 1, 1, true)[0]; m.Body != "a2" {
		t.Errorf("body = %q, want a2", m.Body)
	}
}

func TestDeadLetterRedrive(t *testing.T) {
	c := newClient(t, endpoint())
	dead := newTestQueue(t, c, "")
	queue := newTestQueue(t, c, dead)
	send(t.Context(), t, c, queue, message("g", "poison"))

	for i := 1; i <= maxReceiveCount; i++ {
		m := receive(t, c, queue, 1, 1, false)[0]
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
		if msgs := poll(t, c, queue, maxReceive); len(msgs) != 0 {
			t.Fatalf("received a %d. time", msgs[0].ReceiveCount)
		}
		if msgs := poll(t, c, dead, maxReceive); len(msgs) != 0 {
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
	ctx, sc := tracedContext(t)
	m := message("g", "traced")
	m.Attributes = map[string]string{"kind": "test"}
	send(ctx, t, c, queue, m)

	got := receive(t, c, queue, 1, 1, true)[0]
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
