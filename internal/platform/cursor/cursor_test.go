package cursor

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/config"
)

var (
	keyV1 = config.CursorKey{Version: "v1", Key: bytes.Repeat([]byte{1}, 32)}
	keyV2 = config.CursorKey{Version: "v2", Key: bytes.Repeat([]byte{2}, 32)}
)

func newCodec(t *testing.T, keys ...config.CursorKey) *Codec {
	t.Helper()
	c, err := New(keys)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func encode(t *testing.T, c *Codec, sort string, filter any, keys ...any) string {
	t.Helper()
	token, err := c.Encode(sort, filter, keys)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func assertInvalid(t *testing.T, name string, err error) {
	t.Helper()
	e, ok := errors.AsType[*apperr.Error](err)
	if !ok || e.Code != apperr.CodeInvalidCursor || e.Status != http.StatusBadRequest {
		t.Errorf("%s: error = %v, want invalid_cursor", name, err)
		return
	}
	if e.Message != "the cursor is invalid" || e.Err != nil || len(e.Details) != 0 {
		t.Errorf("%s: error says too much: %v", name, e)
	}
}

func TestNewRejects(t *testing.T) {
	for name, keys := range map[string][]config.CursorKey{
		"none":       nil,
		"no version": {{Key: keyV1.Key}},
		"no key":     {{Version: "v1"}},
	} {
		if _, err := New(keys); err == nil {
			t.Errorf("%s: New succeeded", name)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	c := newCodec(t, keyV1)
	due := "2026-01-02"
	token := encode(t, c, "due_date", map[string]any{"status": "open", "q": "a"}, &due, "id-1", 42, nil)
	if strings.ContainsAny(token, "=+/") {
		t.Errorf("token %q is not unpadded base64url", token)
	}

	var gotDue, gotNull *string
	var id string
	var n int
	gotNull = &due
	// The same filter, built in another order.
	err := c.Decode(token, "due_date", map[string]any{"q": "a", "status": "open"}, &gotDue, &id, &n, &gotNull)
	if err != nil {
		t.Fatal(err)
	}
	if gotDue == nil || *gotDue != due || id != "id-1" || n != 42 || gotNull != nil {
		t.Errorf("decoded %v, %q, %d, %v", gotDue, id, n, gotNull)
	}
}

func TestDecodeRejects(t *testing.T) {
	c := newCodec(t, keyV1)
	filter := map[string]any{"status": "open"}
	token := encode(t, c, "created", filter, "id-1")
	body, mac, _ := strings.Cut(token, ".")

	flip := func(s string, i int) string {
		b := []byte(s)
		if b[i] == 'A' {
			b[i] = 'B'
		} else {
			b[i] = 'A'
		}
		return string(b)
	}
	forged := encoding.EncodeToString([]byte(`{"v":"v1","sort":"created","fh":"x","keys":["id-9"]}`))
	signed := func(data string) string {
		b := encoding.EncodeToString([]byte(data))
		return b + "." + encoding.EncodeToString(sign(keyV1.Key, b))
	}
	for name, bad := range map[string]string{
		"empty":            "",
		"no dot":           body,
		"three parts":      token + ".x",
		"tampered payload": flip(body, 10) + "." + mac,
		"replaced payload": forged + "." + mac,
		"tampered mac":     body + "." + flip(mac, 0),
		"short mac":        body + "." + mac[:10],
		"no mac":           body + ".",
		"bad base64":       "!!!." + mac,
		"bad mac base64":   body + ".!!!",
		"padded":           token + "=",
		"not JSON":         signed("nope"),
		"too long":         strings.Repeat("a", maxTokenLen+1),
		"unknown version":  encode(t, newCodec(t, keyV2), "created", filter, "id-1"),
		"wrong key":        encode(t, newCodec(t, config.CursorKey{Version: "v1", Key: keyV2.Key}), "created", filter, "id-1"),
	} {
		var id string
		assertInvalid(t, name, c.Decode(bad, "created", filter, &id))
	}

	var id, extra string
	var n int
	assertInvalid(t, "other sort", c.Decode(token, "priority", filter, &id))
	assertInvalid(t, "other filter", c.Decode(token, "created", map[string]any{"status": "done"}, &id))
	assertInvalid(t, "no filter", c.Decode(token, "created", nil, &id))
	assertInvalid(t, "key count", c.Decode(token, "created", filter, &id, &extra))
	assertInvalid(t, "key type", c.Decode(token, "created", filter, &n))
}

func TestRotation(t *testing.T) {
	old := encode(t, newCodec(t, keyV1), "created", nil, "id-1")
	rotated := newCodec(t, keyV2, keyV1)

	var id string
	if err := rotated.Decode(old, "created", nil, &id); err != nil || id != "id-1" {
		t.Errorf("old token: %q, %v", id, err)
	}
	fresh := encode(t, rotated, "created", nil, "id-2")
	if err := newCodec(t, keyV2).Decode(fresh, "created", nil, &id); err != nil || id != "id-2" {
		t.Errorf("new token with the current key: %q, %v", id, err)
	}
	assertInvalid(t, "new token, old key only", newCodec(t, keyV1).Decode(fresh, "created", nil, &id))
}

func TestEncodeFails(t *testing.T) {
	c := newCodec(t, keyV1)
	for name, call := range map[string]struct {
		filter any
		keys   []any
	}{
		"filter":   {filter: func() {}},
		"key":      {keys: []any{make(chan int)}},
		"too long": {keys: []any{strings.Repeat("a", maxTokenLen)}},
	} {
		if _, err := c.Encode("created", call.filter, call.keys); err == nil {
			t.Errorf("%s: Encode succeeded", name)
		}
	}
}

// The tokens here are correctly signed and bound, so only the length can reject
// them.
func TestDecodeLengthLimit(t *testing.T) {
	c := newCodec(t, keyV1)
	var token string
	var n int
	for n = 1; len(token) < maxTokenLen; n++ {
		token = encode(t, c, "created", nil, strings.Repeat("a", n))
	}
	if len(token) != maxTokenLen {
		t.Fatalf("token length = %d, want %d", len(token), maxTokenLen)
	}
	var got string
	if err := c.Decode(token, "created", nil, &got); err != nil {
		t.Errorf("token of %d characters: %v", len(token), err)
	}

	body, _, _ := strings.Cut(token, ".")
	data, err := encoding.DecodeString(body)
	if err != nil {
		t.Fatal(err)
	}
	longer := encoding.EncodeToString(bytes.Replace(data, []byte(`["a`), []byte(`["aa`), 1))
	long := longer + "." + encoding.EncodeToString(sign(keyV1.Key, longer))
	if len(long) <= maxTokenLen {
		t.Fatalf("token length = %d, want over %d", len(long), maxTokenLen)
	}
	assertInvalid(t, "signed but too long", c.Decode(long, "created", nil, &got))
}
