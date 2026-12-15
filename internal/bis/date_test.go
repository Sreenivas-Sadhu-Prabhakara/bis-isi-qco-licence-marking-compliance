package bis

import (
	"testing"
	"time"
)

func TestParseDateRejectsImpossibleDays(t *testing.T) {
	for _, raw := range []string{"2026-02-30", "2027-02-29", "2026-13-01", "2026-00-10", "15/12/2026", "2026-12-1", "yesterday"} {
		if _, err := ParseDate(raw); err == nil {
			t.Errorf("ParseDate(%q) was accepted; it should not be", raw)
		}
	}
	if d, err := ParseDate("2028-02-29"); err != nil || d.Day != 29 {
		t.Errorf("ParseDate(2028-02-29) = %v, %v; 2028 is a leap year", d, err)
	}
}

func TestParseDateEmptyIsNotRecorded(t *testing.T) {
	d, err := ParseDate("   ")
	if err != nil {
		t.Fatalf("an empty date is not an error, it is 'not recorded': %v", err)
	}
	if !d.Zero() {
		t.Fatalf("an empty date must be the zero date, got %v", d)
	}
	if d.String() != "" {
		t.Fatalf("the zero date renders as an empty string, got %q", d.String())
	}
}

func TestDaysBetween(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2026-12-15", "2026-12-15", 0},
		{"2026-12-15", "2026-12-16", 1},
		{"2026-12-16", "2026-12-15", -1},
		// Across a leap day.
		{"2028-02-28", "2028-03-01", 2},
		{"2029-02-28", "2029-03-01", 1},
		// Across a year end.
		{"2026-12-31", "2027-01-01", 1},
	}
	for _, c := range cases {
		got := DaysBetween(MustParseDate(c.a), MustParseDate(c.b))
		if got != c.want {
			t.Errorf("DaysBetween(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestAddMonthsClampsToMonthEnd(t *testing.T) {
	cases := []struct {
		from   string
		months int
		want   string
	}{
		{"2026-12-31", 2, "2027-02-28"},
		{"2027-12-31", 2, "2028-02-29"}, // 2028 is a leap year
		{"2028-02-29", 12, "2029-02-28"},
		{"2026-01-31", 1, "2026-02-28"},
		{"2026-03-15", 12, "2027-03-15"},
		{"2026-03-15", -3, "2025-12-15"},
		{"2026-01-15", -1, "2025-12-15"},
	}
	for _, c := range cases {
		got := AddMonths(MustParseDate(c.from), c.months)
		if got.String() != c.want {
			t.Errorf("AddMonths(%s, %d) = %s, want %s", c.from, c.months, got, c.want)
		}
	}
	if got := AddMonths(Date{}, 6); !got.Zero() {
		t.Errorf("AddMonths on a not-recorded date must stay not recorded, got %s", got)
	}
}

func TestValidThrough(t *testing.T) {
	cases := []struct {
		granted string
		months  int
		want    string
	}{
		// The ordinary reading: the day before the anniversary.
		{"2026-01-01", 12, "2026-12-31"},
		{"2026-04-15", 24, "2028-04-14"},
		// Clamped back into a shorter month: the clamped day is already the end
		// of the period, so nothing further comes off it.
		{"2026-12-31", 2, "2027-02-28"},
		{"2026-01-31", 1, "2026-02-28"},
	}
	for _, c := range cases {
		got := ValidThrough(MustParseDate(c.granted), c.months)
		if got.String() != c.want {
			t.Errorf("ValidThrough(%s, %d) = %s, want %s", c.granted, c.months, got, c.want)
		}
	}
	if got := ValidThrough(MustParseDate("2026-01-01"), 0); !got.Zero() {
		t.Error("with no validity period there is nothing to project; the result must stay not recorded")
	}
	if got := ValidThrough(Date{}, 12); !got.Zero() {
		t.Error("with no grant date there is nothing to project from")
	}
}

func TestWeekend(t *testing.T) {
	saturday := MustParseDate("2027-01-30")
	sunday := MustParseDate("2027-01-31")
	monday := MustParseDate("2027-02-01")

	if saturday.Weekday() != time.Saturday {
		t.Fatalf("fixture is wrong: 2027-01-30 is a %s", saturday.Weekday())
	}
	if !saturday.Weekend() || !sunday.Weekend() {
		t.Error("Saturday and Sunday are weekend days")
	}
	if monday.Weekend() {
		t.Error("Monday is not a weekend day")
	}
	// The date itself is never moved: this tool asserts no non-working-day rule.
	if got := AddDays(saturday, 0); !got.Equal(saturday) {
		t.Error("a weekend date must not be shifted by this package")
	}
}

func TestJSONRoundTrip(t *testing.T) {
	d := MustParseDate("2027-03-09")
	raw, err := d.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `"2027-03-09"` {
		t.Fatalf("marshalled as %s", raw)
	}
	var back Date
	if err := back.UnmarshalJSON(raw); err != nil {
		t.Fatal(err)
	}
	if !back.Equal(d) {
		t.Fatalf("round trip gave %s", back)
	}
	var zero Date
	if err := zero.UnmarshalJSON([]byte(`""`)); err != nil {
		t.Fatal(err)
	}
	if !zero.Zero() {
		t.Fatal(`"" must unmarshal to the not-recorded date`)
	}
	// A data file written by an older build stored the three numbers.
	var object Date
	if err := object.UnmarshalJSON([]byte(`{"year":2027,"month":3,"day":9}`)); err != nil {
		t.Fatal(err)
	}
	if !object.Equal(d) {
		t.Fatalf("object form gave %s", object)
	}
}
