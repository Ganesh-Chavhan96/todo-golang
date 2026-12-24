package httptransport

import (
	"fmt"
	"regexp"
	"unicode/utf8"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
)

// The patterns of the spec. Its \s is that of ECMAScript, which unlike that of
// Go includes the vertical tab, the Unicode spaces and U+FEFF.
const (
	notAtOrSpace = `[^@\s\x0B\p{Z}\x{FEFF}]+`
	emailExpr    = notAtOrSpace + `@` + notAtOrSpace + `\.` + notAtOrSpace
	usernameExpr = `[A-Za-z0-9_]{3,32}`
)

var (
	emailPattern        = regexp.MustCompile(`^` + emailExpr + `$`)
	usernamePattern     = regexp.MustCompile(`^` + usernameExpr + `$`)
	identifierPattern   = regexp.MustCompile(`^(` + usernameExpr + `|` + emailExpr + `)$`)
	newPasswordPattern  = regexp.MustCompile(`^[^\x00-\x1F\x7F]+$`)
	refreshTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
)

// rule is a string schema of the spec.
type rule struct {
	min, max int // in characters
	pattern  *regexp.Regexp
	mismatch string // the issue when the pattern doesn't match
}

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

// check adds the first failure of value, if any.
func (v *validation) check(field, value string, r rule) {
	switch n := utf8.RuneCountInString(value); {
	case n == 0:
		v.add(field, "is required")
	case n < r.min:
		v.add(field, fmt.Sprintf("must be at least %d characters", r.min))
	case n > r.max:
		v.add(field, fmt.Sprintf("must be at most %d characters", r.max))
	case r.pattern != nil && !r.pattern.MatchString(value):
		v.add(field, r.mismatch)
	}
}

func (v *validation) email(field, value string) {
	v.check(field, value, rule{3, 254, emailPattern, "must be a valid email address"})
}

func (v *validation) username(field, value string) {
	v.check(field, value, rule{3, 32, usernamePattern, "must contain only letters, digits and underscores"})
}

func (v *validation) identifier(field, value string) {
	v.check(field, value, rule{3, 254, identifierPattern, "must be a username or an email address"})
}

// displayName checks a trimmed value, so an empty one was blank.
func (v *validation) displayName(field, value string) {
	if value == "" {
		v.add(field, "must not be blank")
		return
	}
	v.check(field, value, rule{min: 1, max: 64})
}

func (v *validation) newPassword(field, value string) {
	v.check(field, value, rule{8, 128, newPasswordPattern, "must not contain control characters"})
}

func (v *validation) existingPassword(field, value string) {
	v.check(field, value, rule{min: 1, max: 128})
}

func (v *validation) refreshToken(field, value string) {
	v.check(field, value, rule{43, 43, refreshTokenPattern, "must be a refresh token"})
}
