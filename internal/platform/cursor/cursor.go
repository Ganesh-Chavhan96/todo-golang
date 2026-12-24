// Package cursor issues and checks the opaque page cursors of list endpoints.
//
// A token is base64url(JSON{v,sort,fh,keys}) "." base64url(HMAC-SHA256 of the
// first part), without padding. It is signed, not encrypted: clients can read
// the keys, so never put a secret in them.
//
// A token is bound to a sort and a filter. The filter is hashed as the JSON that
// encoding/json writes for it, so pass a map (whose keys are sorted) or a struct
// (whose fields have a fixed order), built the same way on Encode and Decode.
// A nil slice and an empty slice are different filters. Put everything that
// scopes the list into the filter, such as the endpoint and the project ID;
// otherwise a cursor of one list is accepted by another.
package cursor

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/config"
)

// maxTokenLen is the longest cursor the API accepts.
const maxTokenLen = 2048

var encoding = base64.RawURLEncoding.Strict()

// Codec encodes and decodes cursors. It is safe for concurrent use.
type Codec struct {
	keys []config.CursorKey // the current key is first
}

type payload struct {
	V    string            `json:"v"`
	Sort string            `json:"sort"`
	FH   string            `json:"fh"`
	Keys []json.RawMessage `json:"keys"`
}

// New returns a Codec that signs with keys[0] and verifies with any of keys.
func New(keys []config.CursorKey) (*Codec, error) {
	if len(keys) == 0 {
		return nil, errors.New("cursor: no keys")
	}
	for i, k := range keys {
		if k.Version == "" || len(k.Key) == 0 {
			return nil, fmt.Errorf("cursor: key %d has no version or no key", i+1)
		}
	}
	own := slices.Clone(keys)
	for i := range own {
		own[i].Key = bytes.Clone(own[i].Key)
	}
	return &Codec{keys: own}, nil
}

// Encode returns a cursor holding keys, the sort key values of the last item of
// a page, in the order Decode gets them back. It fails if the filter or a key
// can't be marshaled, or if the cursor would be too long to be accepted.
func (c *Codec) Encode(sort string, filter any, keys []any) (string, error) {
	fh, err := filterHash(sort, filter)
	if err != nil {
		return "", err
	}
	p := payload{V: c.keys[0].Version, Sort: sort, FH: fh, Keys: make([]json.RawMessage, len(keys))}
	for i, k := range keys {
		if p.Keys[i], err = json.Marshal(k); err != nil {
			return "", fmt.Errorf("cursor: marshal key %d: %w", i+1, err)
		}
	}
	data, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("cursor: marshal payload: %w", err)
	}
	body := encoding.EncodeToString(data)
	token := body + "." + encoding.EncodeToString(sign(c.keys[0].Key, body))
	if len(token) > maxTokenLen {
		return "", fmt.Errorf("cursor: token is %d characters, over %d", len(token), maxTokenLen)
	}
	return token, nil
}

// Decode checks token against sort and filter and unmarshals its keys into dest,
// one pointer for each key that was passed to Encode:
//
//	var due *string // nil for a null key
//	var id string
//	err := codec.Decode(token, "due_date", filter, &due, &id)
//
// A null key sets a pointer, slice or map to nil and leaves any other value
// unchanged, so use a pointer for a key that can be null.
//
// Every failure is the same apperr invalid_cursor error. dest must not be used
// after an error.
func (c *Codec) Decode(token, sort string, filter any, dest ...any) error {
	fh, err := filterHash(sort, filter)
	if err != nil {
		return err
	}
	p, ok := c.verify(token)
	if !ok || p.Sort != sort || p.FH != fh || len(p.Keys) != len(dest) {
		return invalid()
	}
	for i, k := range p.Keys {
		if err := json.Unmarshal(k, dest[i]); err != nil { //nolint:gosec // G602: the lengths are equal
			return invalid()
		}
	}
	return nil
}

// verify returns the payload of a token that has a good signature.
func (c *Codec) verify(token string) (payload, bool) {
	var p payload
	if len(token) > maxTokenLen {
		return p, false
	}
	body, mac, ok := strings.Cut(token, ".")
	if !ok {
		return p, false
	}
	data, err := encoding.DecodeString(body)
	if err != nil {
		return p, false
	}
	sum, err := encoding.DecodeString(mac)
	if err != nil {
		return p, false
	}
	// The version picks the key, so it is read before the signature is checked.
	// Nothing else is used until then.
	if err := json.Unmarshal(data, &p); err != nil {
		return p, false
	}
	i := slices.IndexFunc(c.keys, func(k config.CursorKey) bool { return k.Version == p.V })
	if i < 0 || !hmac.Equal(sum, sign(c.keys[i].Key, body)) {
		return p, false
	}
	return p, true
}

func invalid() error {
	return apperr.InvalidCursor("the cursor is invalid")
}

func sign(key []byte, body string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(body))
	return h.Sum(nil)
}

func filterHash(sort string, filter any) (string, error) {
	data, err := json.Marshal([]any{sort, filter})
	if err != nil {
		return "", fmt.Errorf("cursor: marshal filter: %w", err)
	}
	sum := sha256.Sum256(data)
	return encoding.EncodeToString(sum[:]), nil
}
