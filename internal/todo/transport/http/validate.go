package httptransport

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"unicode/utf8"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

// The limits of the spec.
const (
	defaultLimit = 25
	maxLimit     = 100
	maxCursor    = 2048
)

// idPattern is the ID schema of the spec: a UUIDv7 in lowercase.
var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// validation collects the field errors of a request.
type validation struct {
	details []apperr.Detail
}

func (v *validation) add(field, issue string) {
	v.details = append(v.details, apperr.Detail{Field: field, Issue: issue})
}

func (v *validation) err() error {
	if len(v.details) == 0 {
		return nil
	}
	return apperr.ValidationFailed("the request is invalid", v.details...)
}

// length checks the number of characters of value.
func (v *validation) length(field, value string, minimum, maximum int) {
	switch n := utf8.RuneCountInString(value); {
	case n < minimum:
		v.add(field, fmt.Sprintf("must be at least %d characters", minimum))
	case n > maximum:
		v.add(field, fmt.Sprintf("must be at most %d characters", maximum))
	}
}

func (v *validation) id(field, value string) {
	if !idPattern.MatchString(value) {
		v.add(field, "must be a UUID")
	}
}

// projectName checks a trimmed value, so an empty one was blank or omitted.
func (v *validation) projectName(field, value string) {
	if value == "" {
		v.add(field, "must not be blank")
		return
	}
	v.length(field, value, 1, 100)
}

// title checks the trimmed title of a todo or subtask, so an empty one was
// blank or omitted.
func (v *validation) title(field, value string) {
	if value == "" {
		v.add(field, "must not be blank")
		return
	}
	v.length(field, value, 1, 200)
}

// moveRefs checks the before_id and after_id of a todo or subtask move, where
// nil means omitted. At most one may be sent. That it names another item of the
// target list is for the store to check.
func (v *validation) moveRefs(beforeID, afterID *string) {
	if beforeID != nil {
		v.id(model.FieldBeforeID, *beforeID)
	}
	if afterID != nil {
		v.id(model.FieldAfterID, *afterID)
	}
	if beforeID != nil && afterID != nil {
		v.add(model.FieldAfterID, "can't be sent with before_id")
	}
}

func (v *validation) description(field, value string) {
	v.length(field, value, 0, 2000)
}

// identifier checks a trimmed value.
func (v *validation) identifier(field, value string) {
	if value == "" {
		v.add(field, "is required")
		return
	}
	v.length(field, value, 3, 254)
}

// nullableString reads a field that decodeBody accepts as null. raw is nil if
// the field was omitted. The result is unset if the value is of another type.
func (v *validation) nullableString(field string, raw json.RawMessage) model.Nullable[string] {
	if raw == nil {
		return model.Nullable[string]{}
	}
	var value *string
	if err := json.Unmarshal(raw, &value); err != nil {
		v.add(field, "must be a string or null")
		return model.Nullable[string]{}
	}
	if value == nil {
		return model.Nullable[string]{Set: true, Null: true}
	}
	return model.Nullable[string]{Set: true, Value: *value}
}

// page reads the cursor and limit parameters. A limit is never clamped.
func (v *validation) page(q url.Values) model.PageRequest {
	page := model.PageRequest{Limit: defaultLimit}
	if q.Has("cursor") {
		page.Cursor = q.Get("cursor")
		v.length("cursor", page.Cursor, 1, maxCursor)
	}
	if q.Has("limit") {
		n, err := strconv.Atoi(q.Get("limit"))
		if err != nil || n < 1 || n > maxLimit {
			v.add("limit", fmt.Sprintf("must be a whole number from 1 to %d", maxLimit))
		}
		page.Limit = n
	}
	return page
}
