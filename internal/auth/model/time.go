package model

import "time"

// TimePrecision is the precision of stored times, that of sqlitex.FormatTime:
// 6 fraction digits.
const TimePrecision = time.Microsecond

// TruncateTime returns t in UTC, truncated to TimePrecision and without a
// monotonic clock reading, which is what a stored time reads back as.
func TruncateTime(t time.Time) time.Time { return t.UTC().Truncate(TimePrecision) }
