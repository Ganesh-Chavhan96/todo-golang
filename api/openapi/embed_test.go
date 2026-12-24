package openapi_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/api/openapi"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
)

// The code enum of the Error schema lists every code that apperr can send.
func TestErrorCodeEnum(t *testing.T) {
	codes := []apperr.Code{
		apperr.CodeValidationFailed, apperr.CodeUnauthenticated, apperr.CodeForbidden, apperr.CodeNotFound,
		apperr.CodeMethodNotAllowed, apperr.CodeConflict, apperr.CodePayloadTooLarge, apperr.CodeInvalidCursor,
		apperr.CodeRateLimited, apperr.CodeUnavailable, apperr.CodeInternal,
	}
	enum := regexp.MustCompile(`(?m)^ +- validation_failed\n(?: +- [a-z_]+\n)+`)
	for name, spec := range map[string][]byte{"auth": openapi.AuthYAML, "todo": openapi.TodoYAML} {
		block := enum.FindString(strings.ReplaceAll(string(spec), "\r\n", "\n"))
		var listed []apperr.Code
		for _, field := range strings.Fields(block) {
			if field != "-" {
				listed = append(listed, apperr.Code(field))
			}
		}
		for _, code := range codes {
			if !slices.Contains(listed, code) {
				t.Errorf("%s.yaml: the enum %v has no %s", name, listed, code)
			}
		}
		if len(listed) != len(codes) {
			t.Errorf("%s.yaml: the enum has %d codes, apperr has %d", name, len(listed), len(codes))
		}
	}
}
