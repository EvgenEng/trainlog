package workout

import (
	"testing"
	"time"
)

func TestParseDate(t *testing.T) {
	d, err := ParseDate("2026-12-19")
	if err != nil {
		t.Fatal(err)
	}
	if d != (Date{2026, time.December, 19}) || d.String() != "2026-12-19" {
		t.Errorf("got %v", d)
	}

	for _, bad := range []string{"", "19.12.2026", "2026-13-01", "2026-02-30", "вчера"} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("ParseDate(%q) succeeded", bad)
		}
	}
}

func TestDateOfUsesLocation(t *testing.T) {
	moscow := time.FixedZone("MSK", 3*60*60)
	// 22:30 UTC on the 18th is already the 19th in Moscow.
	ts := time.Date(2026, 12, 18, 22, 30, 0, 0, time.UTC)

	if got := DateOf(ts); got != (Date{2026, time.December, 18}) {
		t.Errorf("UTC: %v", got)
	}
	if got := DateOf(ts.In(moscow)); got != (Date{2026, time.December, 19}) {
		t.Errorf("MSK: %v", got)
	}
}

func TestDateArithmetic(t *testing.T) {
	d := Date{2026, time.December, 31}

	if got := d.AddDays(1); got != (Date{2027, time.January, 1}) {
		t.Errorf("AddDays(1) = %v", got)
	}
	if got := (Date{2028, time.March, 1}).AddDays(-1); got != (Date{2028, time.February, 29}) {
		t.Errorf("leap year: %v", got)
	}
	if d.Weekday() != time.Thursday {
		t.Errorf("Weekday = %v", d.Weekday())
	}
	next, same := d.AddDays(1), d
	if d.Compare(next) != -1 || d.Compare(same) != 0 || next.Compare(d) != 1 {
		t.Error("Compare is inconsistent")
	}
}
