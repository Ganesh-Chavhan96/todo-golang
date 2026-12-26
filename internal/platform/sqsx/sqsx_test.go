package sqsx

import (
	"context"
	"crypto/md5" //nolint:gosec // SQS checksums are MD5
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/baggage"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const testQueue = "http://queue.invalid/000000000000/events.fifo"

// request is what the stub server saw.
type request struct {
	path      string
	operation string
	auth      string
	body      map[string]any
}

// stub is an SQS server that answers each operation with a fixed JSON document.
type stub struct {
	status    int // 200 if zero
	responses map[string]string
	requests  []request
}

func (s *stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	req := request{
		path:      r.URL.Path,
		operation: strings.TrimPrefix(r.Header.Get("X-Amz-Target"), "AmazonSQS."),
		auth:      r.Header.Get("Authorization"),
	}
	data, err := io.ReadAll(r.Body)
	if err == nil {
		err = json.Unmarshal(data, &req.body)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.requests = append(s.requests, req)

	w.Header().Set("Content-Type", "application/x-amz-json-1.0")
	if s.status != 0 {
		w.WriteHeader(s.status)
	}
	response := s.responses[req.operation]
	if response == "" {
		response = "{}"
	}
	_, _ = io.WriteString(w, response)
}

// isolateAWS keeps the SDK away from the configuration of the machine, and
// points its own endpoint variables somewhere that Options must override.
func isolateAWS(t *testing.T) {
	t.Helper()
	missing := filepath.Join(t.TempDir(), "none")
	for name, value := range map[string]string{
		"AWS_ACCESS_KEY_ID":           "test-key",
		"AWS_SECRET_ACCESS_KEY":       "test-secret",
		"AWS_SESSION_TOKEN":           "",
		"AWS_PROFILE":                 "",
		"AWS_REGION":                  "us-east-1",
		"AWS_CONFIG_FILE":             missing,
		"AWS_SHARED_CREDENTIALS_FILE": missing,
		"AWS_ENDPOINT_URL":            "http://wrong.invalid",
		"AWS_ENDPOINT_URL_SQS":        "http://wrong-sqs.invalid",
	} {
		t.Setenv(name, value)
	}
}

func newStubClient(t *testing.T, s *stub, region string) *Client {
	t.Helper()
	isolateAWS(t)
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	c, err := New(t.Context(), Options{Endpoint: server.URL + "/stub", Region: region})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// usePropagator sets the global propagator that the services use.
func usePropagator(t *testing.T) {
	t.Helper()
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{}))
	t.Cleanup(func() { otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator()) })
}

// tracedContext returns a context with a span context, a trace state and
// baggage.
func tracedContext(t *testing.T) (context.Context, trace.SpanContext) {
	t.Helper()
	state, err := trace.ParseTraceState("vendor=value")
	if err != nil {
		t.Fatal(err)
	}
	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{1, 2, 3},
		SpanID:     trace.SpanID{4, 5, 6},
		TraceFlags: trace.FlagsSampled,
		TraceState: state,
	})
	member, err := baggage.NewMember("tenant", "acme")
	if err != nil {
		t.Fatal(err)
	}
	bag, err := baggage.New(member)
	if err != nil {
		t.Fatal(err)
	}
	return baggage.ContextWithBaggage(trace.ContextWithSpanContext(t.Context(), sc), bag), sc
}

func TestNewEmptyEndpoint(t *testing.T) {
	if c, err := New(t.Context(), Options{Region: "us-east-1"}); err == nil || c != nil {
		t.Errorf("New = %v, %v; want an error", c, err)
	}
}

func TestEndpointAndRegion(t *testing.T) {
	for _, tt := range []struct{ name, option, want string }{
		{"region from environment", "", "us-east-1"},
		{"region from options", "eu-west-1", "eu-west-1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := &stub{responses: map[string]string{"GetQueueUrl": `{"QueueUrl":"` + testQueue + `"}`}}
			c := newStubClient(t, s, tt.option)
			got, err := c.QueueURL(t.Context(), "events.fifo")
			if err != nil || got != testQueue {
				t.Fatalf("QueueURL = %q, %v", got, err)
			}
			if len(s.requests) != 1 {
				t.Fatalf("requests = %d, want 1", len(s.requests))
			}
			r := s.requests[0]
			if r.path != "/stub" || r.operation != "GetQueueUrl" || r.body["QueueName"] != "events.fifo" {
				t.Errorf("request = %+v", r)
			}
			if !strings.Contains(r.auth, "Credential=test-key/") || !strings.Contains(r.auth, "/"+tt.want+"/sqs/") {
				t.Errorf("authorization = %q, want region %s", r.auth, tt.want)
			}
			if got := aws.ToString(c.SQS().Options().BaseEndpoint); !strings.HasSuffix(got, "/stub") {
				t.Errorf("BaseEndpoint = %q", got)
			}
		})
	}
}

func TestSendInputValidation(t *testing.T) {
	valid := Message{GroupID: "g", DedupID: "d", Body: "b"}
	s := &stub{}
	c := newStubClient(t, s, "")
	for name, change := range map[string]func(*Message){
		"no group id":     func(m *Message) { m.GroupID = "" },
		"no dedup id":     func(m *Message) { m.DedupID = "" },
		"no body":         func(m *Message) { m.Body = "" },
		"empty attribute": func(m *Message) { m.Attributes = map[string]string{"a": ""} },
	} {
		m := valid
		change(&m)
		if _, err := c.Send(t.Context(), testQueue, m); err == nil {
			t.Errorf("%s: Send succeeded", name)
		}
	}
	if len(s.requests) != 0 {
		t.Errorf("requests = %+v, want none", s.requests)
	}
}

func TestSendAttributeLimit(t *testing.T) {
	usePropagator(t)
	traced, _ := tracedContext(t) // adds traceparent, tracestate and baggage
	tests := []struct {
		name string
		ctx  context.Context
		user int
		ok   bool
	}{
		{"10 user", t.Context(), 10, true},
		{"11 user", t.Context(), 11, false},
		{"7 user and 3 trace", traced, 7, true},
		{"8 user and 3 trace", traced, 8, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attrs := map[string]string{}
			for i := range tt.user {
				attrs["a"+strconv.Itoa(i)] = "v"
			}
			got, err := messageAttributes(tt.ctx, Message{GroupID: "g", DedupID: "d", Body: "b", Attributes: attrs})
			if (err == nil) != tt.ok {
				t.Errorf("messageAttributes = %d attributes, %v; want ok %v", len(got), err, tt.ok)
			}
		})
	}
}

func TestSendRequest(t *testing.T) {
	usePropagator(t)
	sum := md5.Sum([]byte("hello")) //nolint:gosec // as above
	s := &stub{responses: map[string]string{
		"SendMessage": `{"MessageId":"m1","MD5OfMessageBody":"` + hex.EncodeToString(sum[:]) + `"}`,
	}}
	c := newStubClient(t, s, "")
	ctx, _ := tracedContext(t)

	id, err := c.Send(ctx, testQueue, Message{
		GroupID: "g", DedupID: "d", Body: "hello", Attributes: map[string]string{"kind": "test"},
	})
	if err != nil || id != "m1" {
		t.Fatalf("Send = %q, %v; want m1", id, err)
	}
	body := s.requests[0].body
	for name, want := range map[string]string{
		"QueueUrl": testQueue, "MessageGroupId": "g", "MessageDeduplicationId": "d", "MessageBody": "hello",
	} {
		if body[name] != want {
			t.Errorf("%s = %v, want %s", name, body[name], want)
		}
	}
	got, err := json.Marshal(body["MessageAttributes"])
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"baggage":{"DataType":"String","StringValue":"tenant=acme"},` +
		`"kind":{"DataType":"String","StringValue":"test"},` +
		`"traceparent":{"DataType":"String","StringValue":"00-01020300000000000000000000000000-0405060000000000-01"},` +
		`"tracestate":{"DataType":"String","StringValue":"vendor=value"}}`
	if string(got) != want {
		t.Errorf("attributes = %s\nwant %s", got, want)
	}
}

func TestReceive(t *testing.T) {
	usePropagator(t)
	s := &stub{responses: map[string]string{"ReceiveMessage": `{"Messages":[{
		"Body":"hello","ReceiptHandle":"r1","MessageId":"m1",
		"Attributes":{"ApproximateReceiveCount":"3","MessageGroupId":"g"},
		"MessageAttributes":{
			"kind":{"DataType":"String","StringValue":"test"},
			"blob":{"DataType":"Binary","BinaryValue":"AQI="},
			"traceparent":{"DataType":"String","StringValue":"00-01020300000000000000000000000000-0405060000000000-01"}
		}}]}`}}
	c := newStubClient(t, s, "")

	msgs, err := c.Receive(t.Context(), testQueue, 10, 20*time.Second)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("Receive = %+v, %v; want 1 message", msgs, err)
	}
	m := msgs[0]
	if m.Body != "hello" || m.ReceiptHandle != "r1" || m.MessageID != "m1" || m.GroupID != "g" || m.ReceiveCount != 3 {
		t.Errorf("message = %+v", m)
	}
	if len(m.Attributes) != 2 || m.Attributes["kind"] != "test" || m.Attributes["traceparent"] == "" {
		t.Errorf("attributes = %v", m.Attributes)
	}
	if sc := trace.SpanContextFromContext(m.Ctx); sc.TraceID() != (trace.TraceID{1, 2, 3}) || !sc.IsRemote() {
		t.Errorf("span context = %+v", sc)
	}

	body := s.requests[0].body
	if body["MaxNumberOfMessages"] != 10.0 || body["WaitTimeSeconds"] != 20.0 {
		t.Errorf("request = %v", body)
	}
	for name, want := range map[string][]any{
		"MessageSystemAttributeNames": {"ApproximateReceiveCount", "MessageGroupId"},
		"MessageAttributeNames":       {"All"},
	} {
		if got, _ := body[name].([]any); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", name, body[name], want)
		}
	}
}

func TestReceiveNothing(t *testing.T) {
	c := newStubClient(t, &stub{}, "")
	msgs, err := c.Receive(t.Context(), testQueue, 1, 0)
	if err != nil || len(msgs) != 0 {
		t.Errorf("Receive = %+v, %v; want nothing", msgs, err)
	}
}

func TestReceiveInputValidation(t *testing.T) {
	s := &stub{}
	c := newStubClient(t, s, "")
	for _, tt := range []struct {
		limit int32
		wait  time.Duration
	}{
		{0, 0},
		{11, 0},
		{1, -time.Second},
		{1, 21 * time.Second},
		{1, 500 * time.Millisecond},
	} {
		if _, err := c.Receive(t.Context(), testQueue, tt.limit, tt.wait); err == nil {
			t.Errorf("Receive(limit %d, wait %s) succeeded", tt.limit, tt.wait)
		}
	}
	for _, timeout := range []time.Duration{-time.Second, 12*time.Hour + time.Second, time.Millisecond} {
		if err := c.ChangeVisibility(t.Context(), testQueue, "r1", timeout); err == nil {
			t.Errorf("ChangeVisibility(%s) succeeded", timeout)
		}
	}
	if len(s.requests) != 0 {
		t.Errorf("requests = %+v, want none", s.requests)
	}
}

func TestDeleteAndChangeVisibility(t *testing.T) {
	s := &stub{}
	c := newStubClient(t, s, "")
	if err := c.Delete(t.Context(), testQueue, "r1"); err != nil {
		t.Fatal(err)
	}
	if err := c.ChangeVisibility(t.Context(), testQueue, "r2", 0); err != nil {
		t.Fatal(err)
	}
	if r := s.requests[0]; r.operation != "DeleteMessage" || r.body["ReceiptHandle"] != "r1" {
		t.Errorf("delete request = %+v", r)
	}
	r := s.requests[1]
	// A zero timeout must be sent, not left out.
	if r.operation != "ChangeMessageVisibility" || r.body["ReceiptHandle"] != "r2" || r.body["VisibilityTimeout"] != 0.0 {
		t.Errorf("change visibility request = %+v", r)
	}
}

func TestErrorsWrapSDKErrors(t *testing.T) {
	s := &stub{status: http.StatusBadRequest, responses: map[string]string{}}
	const notFound = `{"__type":"com.amazonaws.sqs#QueueDoesNotExist","message":"no such queue"}`
	for _, op := range []string{
		"SendMessage", "ReceiveMessage", "DeleteMessage", "ChangeMessageVisibility", "GetQueueAttributes", "GetQueueUrl",
	} {
		s.responses[op] = notFound
	}
	c := newStubClient(t, s, "")
	ctx := t.Context()

	_, sendErr := c.Send(ctx, testQueue, Message{GroupID: "g", DedupID: "d", Body: "b"})
	_, receiveErr := c.Receive(ctx, testQueue, 1, 0)
	_, urlErr := c.QueueURL(ctx, "missing.fifo")
	for name, err := range map[string]error{
		"Send":             sendErr,
		"Receive":          receiveErr,
		"Delete":           c.Delete(ctx, testQueue, "r"),
		"ChangeVisibility": c.ChangeVisibility(ctx, testQueue, "r", 0),
		"Ping":             c.Ping(ctx, testQueue),
		"QueueURL":         urlErr,
	} {
		var target *types.QueueDoesNotExist
		if !errors.As(err, &target) {
			t.Errorf("%s: %v, want QueueDoesNotExist", name, err)
		}
	}
}

func TestAttributeCarrier(t *testing.T) {
	c := AttributeCarrier{"number": {DataType: aws.String("Binary"), BinaryValue: []byte{1}}}
	c.Set("a", "1")
	c.Set("b", "2")
	c.Set("b", "3")
	c.Set("empty", "")

	for key, want := range map[string]string{"a": "1", "b": "3", "empty": "", "missing": "", "number": ""} {
		if got := c.Get(key); got != want {
			t.Errorf("Get(%q) = %q, want %q", key, got, want)
		}
	}
	if got := aws.ToString(c["a"].DataType); got != "String" {
		t.Errorf("DataType = %q, want String", got)
	}
	keys := c.Keys()
	slices.Sort(keys)
	if want := []string{"a", "b", "number"}; !slices.Equal(keys, want) {
		t.Errorf("Keys = %v, want %v", keys, want)
	}
}

func TestTraceRoundTrip(t *testing.T) {
	usePropagator(t)
	ctx, sc := tracedContext(t)
	carrier := AttributeCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)

	got := otel.GetTextMapPropagator().Extract(context.Background(), carrier)
	if remote := trace.SpanContextFromContext(got); !remote.Equal(sc.WithRemote(true)) {
		t.Errorf("span context = %+v, want %+v", remote, sc)
	}
	if v := baggage.FromContext(got).Member("tenant").Value(); v != "acme" {
		t.Errorf("baggage tenant = %q, want acme", v)
	}
}

func TestErrorsOmitCredentials(t *testing.T) {
	const denied = `{"__type":"com.amazonaws.sqs#AccessDeniedException","message":"denied"}`
	s := &stub{status: http.StatusForbidden, responses: map[string]string{
		"SendMessage": denied, "ReceiveMessage": denied, "DeleteMessage": denied,
		"ChangeMessageVisibility": denied, "GetQueueAttributes": denied, "GetQueueUrl": denied,
	}}
	isolateAWS(t)
	const key, secret, token = "AKIDLEAKCHECK", "secret-leak-check", "token-leak-check"
	t.Setenv("AWS_ACCESS_KEY_ID", key)
	t.Setenv("AWS_SECRET_ACCESS_KEY", secret)
	t.Setenv("AWS_SESSION_TOKEN", token)
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	c, err := New(t.Context(), Options{Endpoint: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()

	_, sendErr := c.Send(ctx, testQueue, Message{GroupID: "g", DedupID: "d", Body: "b"})
	_, receiveErr := c.Receive(ctx, testQueue, 1, 0)
	_, urlErr := c.QueueURL(ctx, "events.fifo")
	for name, err := range map[string]error{
		"Send":             sendErr,
		"Receive":          receiveErr,
		"Delete":           c.Delete(ctx, testQueue, "r"),
		"ChangeVisibility": c.ChangeVisibility(ctx, testQueue, "r", 0),
		"Ping":             c.Ping(ctx, testQueue),
		"QueueURL":         urlErr,
	} {
		if err == nil {
			t.Errorf("%s succeeded", name)
			continue
		}
		for _, value := range []string{key, secret, token} {
			if strings.Contains(err.Error(), value) {
				t.Errorf("%s: error contains a credential: %v", name, err)
			}
		}
	}
}

func TestDepth(t *testing.T) {
	s := &stub{responses: map[string]string{"GetQueueAttributes": `{"Attributes":{` +
		`"ApproximateNumberOfMessages":"3","ApproximateNumberOfMessagesNotVisible":"2"}}`}}
	server := httptest.NewServer(s)
	defer server.Close()
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_ACCESS_KEY_ID", "x")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "x")
	c, err := New(t.Context(), Options{Endpoint: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := c.Depth(t.Context(), testQueue); err != nil || n != 5 {
		t.Errorf("Depth = %d, %v, want 5", n, err)
	}
	s.responses["GetQueueAttributes"] = `{"Attributes":{}}`
	if _, err := c.Depth(t.Context(), testQueue); err == nil {
		t.Error("Depth without the attributes succeeded")
	}
}
