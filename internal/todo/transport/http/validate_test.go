package httptransport

import (
	"slices"
	"strings"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
)

// fields returns the fields of the validation error of v.
func fields(v validation) []string {
	err := v.err()
	if err == nil {
		return nil
	}
	var out []string
	for _, d := range apperr.From(err).Details {
		out = append(out, d.Field)
	}
	return out
}

func TestValidateTitle(t *testing.T) {
	for _, tt := range []struct {
		name, value string
		valid       bool
	}{
		{"one character", "a", true},
		{"200 characters, not bytes", strings.Repeat("é", 200), true},
		{"201 characters", strings.Repeat("a", 201), false},
		{"blank", "", false},
	} {
		var v validation
		v.title("title", tt.value)
		var want []string
		if !tt.valid {
			want = []string{"title"}
		}
		if got := fields(v); !slices.Equal(got, want) {
			t.Errorf("%s: fields = %v, want %v", tt.name, got, want)
		}
	}
}

func TestValidateMoveRefs(t *testing.T) {
	id, other, bad := "01932a6b-7c00-7000-8000-0000000000b2", "01932a6b-7c00-7000-8000-0000000000b3", "x"
	empty := ""
	for _, tt := range []struct {
		name          string
		before, after *string
		want          []string
	}{
		{name: "neither"},
		{name: "before", before: &id},
		{name: "after", after: &id},
		{name: "both", before: &id, after: &other, want: []string{"after_id"}},
		{name: "not a UUID", before: &bad, want: []string{"before_id"}},
		{name: "empty", after: &empty, want: []string{"after_id"}},
	} {
		var v validation
		v.moveRefs(tt.before, tt.after)
		if got := fields(v); !slices.Equal(got, tt.want) {
			t.Errorf("%s: fields = %v, want %v", tt.name, got, tt.want)
		}
	}
}
