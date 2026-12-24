package model

import "log/slog"

// The types that carry passwords, hashes or tokens log and print without them.

const redacted = "[REDACTED]"

// LogValue implements slog.LogValuer.
func (u User) LogValue() slog.Value { return slog.GroupValue(slog.String("id", u.ID)) }

// String implements fmt.Stringer.
func (u User) String() string { return u.LogValue().String() }

// GoString implements fmt.GoStringer.
func (u User) GoString() string { return u.String() }

// LogValue implements slog.LogValuer.
func (t RefreshToken) LogValue() slog.Value {
	return slog.GroupValue(slog.String("id", t.ID), slog.String("user_id", t.UserID), slog.String("family_id", t.FamilyID))
}

// String implements fmt.Stringer.
func (t RefreshToken) String() string { return t.LogValue().String() }

// GoString implements fmt.GoStringer.
func (t RefreshToken) GoString() string { return t.String() }

// LogValue implements slog.LogValuer.
func (Tokens) LogValue() slog.Value { return slog.StringValue(redacted) }

// String implements fmt.Stringer.
func (Tokens) String() string { return redacted }

// GoString implements fmt.GoStringer.
func (Tokens) GoString() string { return redacted }

// LogValue implements slog.LogValuer.
func (RegisterInput) LogValue() slog.Value { return slog.StringValue(redacted) }

// String implements fmt.Stringer.
func (RegisterInput) String() string { return redacted }

// GoString implements fmt.GoStringer.
func (RegisterInput) GoString() string { return redacted }

// LogValue implements slog.LogValuer.
func (LoginInput) LogValue() slog.Value { return slog.StringValue(redacted) }

// String implements fmt.Stringer.
func (LoginInput) String() string { return redacted }

// GoString implements fmt.GoStringer.
func (LoginInput) GoString() string { return redacted }
