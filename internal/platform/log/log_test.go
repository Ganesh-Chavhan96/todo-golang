package log

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestJSON(t *testing.T) {
	var buf bytes.Buffer
	ctx := WithRequestID(context.Background(), "req-1")
	FromContext(ctx, New("info", "json", &buf, "auth")).Info("hello")

	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("not JSON: %v: %s", err, buf.String())
	}
	if got["service"] != "auth" || got["request_id"] != "req-1" || got["msg"] != "hello" {
		t.Errorf("got %v", got)
	}
}

func TestText(t *testing.T) {
	var buf bytes.Buffer
	ctx := WithRequestID(context.Background(), "req-1")
	FromContext(ctx, New("info", "text", &buf, "todo")).Info("hello")

	for _, want := range []string{"service=todo", "request_id=req-1", "msg=hello"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("output %q does not contain %q", buf.String(), want)
		}
	}
}

func TestLevel(t *testing.T) {
	var buf bytes.Buffer
	logger := New("warn", "json", &buf, "auth")
	logger.Info("dropped")
	if buf.Len() != 0 {
		t.Errorf("info was logged at level warn: %s", buf.String())
	}
}

func TestNoRequestID(t *testing.T) {
	var buf bytes.Buffer
	ctx := context.Background()
	if id := RequestID(ctx); id != "" {
		t.Errorf("RequestID = %q, want empty", id)
	}
	FromContext(ctx, New("info", "json", &buf, "auth")).Info("hello")
	if strings.Contains(buf.String(), "request_id") {
		t.Errorf("unexpected request_id: %s", buf.String())
	}
}
