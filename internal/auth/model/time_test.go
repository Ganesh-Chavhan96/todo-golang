package model

import (
	"testing"
	"time"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
)

func TestTruncateTime(t *testing.T) {
	zone := time.FixedZone("test", 5*60*60)
	for _, in := range []time.Time{
		time.Now(), // has a monotonic clock reading
		time.Date(2026, 1, 2, 3, 4, 5, 123456789, zone),
		time.Date(2026, 1, 2, 3, 4, 5, 999999999, time.UTC),
		time.Date(1969, 12, 31, 23, 59, 59, 1999, time.UTC),
	} {
		want, err := sqlitex.ParseTime(sqlitex.FormatTime(in))
		if err != nil {
			t.Fatal(err)
		}
		// Compared with ==, so the location and monotonic reading count too.
		if got := TruncateTime(in); got != want {
			t.Errorf("TruncateTime(%v) = %v, a stored time reads back as %v", in, got, want)
		}
	}
}
