package bis

import (
	"strings"
	"testing"
)

func TestLevelOnBoundaries(t *testing.T) {
	tiers := Tiers{NoticeDays: 90, WarnDays: 30, UrgentDays: 7}
	asOf := MustParseDate("2027-01-01")

	cases := []struct {
		due  string
		want Level
		days int
	}{
		// Each tier boundary is inclusive: the boundary day belongs to the
		// narrower tier, and the day after it to the wider one.
		{"2027-04-01", LevelNotice, 90},
		{"2027-04-02", LevelInDate, 91},
		{"2027-01-31", LevelWarn, 30},
		{"2027-02-01", LevelNotice, 31},
		{"2027-01-08", LevelUrgent, 7},
		{"2027-01-09", LevelWarn, 8},
		{"2027-01-01", LevelUrgent, 0}, // the last day itself is not yet lapsed
		{"2026-12-31", LevelLapsed, -1},
		{"2026-10-01", LevelLapsed, -92},
	}
	for _, c := range cases {
		level, days := LevelOn(MustParseDate(c.due), asOf, tiers)
		if days != c.days {
			t.Errorf("LevelOn(%s) days = %d, want %d", c.due, days, c.days)
		}
		if level != c.want {
			t.Errorf("LevelOn(%s) = %s, want %s", c.due, level, c.want)
		}
	}
}

func TestLevelOnRefusesToGuessAtAnUnrecordedDate(t *testing.T) {
	level, days := LevelOn(Date{}, MustParseDate("2027-01-01"), DefaultTiers())
	if level != LevelNotRecorded {
		t.Fatalf("a date that was never recorded is %s, not %s", LevelNotRecorded, level)
	}
	if days != 0 {
		t.Fatalf("no day count can be produced from a date that is not there, got %d", days)
	}
	if got := Timing(level, days); got != "no date recorded" {
		t.Fatalf("Timing for a not-recorded date = %q; it must not read as a number of days", got)
	}
}

// A lapsed deadline reading "0 days left" is the exact bug this guards.
func TestTimingNeverReadsLapsedAsZeroDaysLeft(t *testing.T) {
	cases := []struct {
		level Level
		days  int
		want  string
	}{
		{LevelLapsed, -1, "1 day overdue"},
		{LevelLapsed, -92, "92 days overdue"},
		{LevelUrgent, 0, "last day is today"},
		{LevelUrgent, 1, "1 day left"},
		{LevelInDate, 120, "120 days left"},
		{LevelNotRecorded, 0, "no date recorded"},
	}
	for _, c := range cases {
		got := Timing(c.level, c.days)
		if got != c.want {
			t.Errorf("Timing(%s, %d) = %q, want %q", c.level, c.days, got, c.want)
		}
		if c.level == LevelLapsed && strings.Contains(got, "left") {
			t.Errorf("Timing(%s, %d) = %q: a lapsed deadline must never say 'left'", c.level, c.days, got)
		}
	}
}

func TestNotRecordedIsNeverTreatedAsClear(t *testing.T) {
	if !LevelNotRecorded.NeedsAction() {
		t.Error("a record nobody entered needs action")
	}
	if LevelNotRecorded.Colour() == "green" || LevelNotRecorded.Colour() == "grey" {
		t.Errorf("not-recorded renders %q; grey or green reads as 'nothing to do here'", LevelNotRecorded.Colour())
	}
	if LevelNotRecorded.Rank() >= LevelWarn.Rank() {
		t.Error("not knowing whether a licence is valid ranks worse than knowing it expires soon")
	}
	if LevelNotRecorded.Rank() <= LevelLapsed.Rank() {
		t.Error("a lapsed licence is still the worst thing on the board")
	}
}

func TestWorse(t *testing.T) {
	if got := Worse(LevelInDate, LevelNotRecorded); got != LevelNotRecorded {
		t.Errorf("Worse(inDate, notRecorded) = %s: a good deadline must never mask a missing one", got)
	}
	if got := Worse(LevelNotRecorded, LevelLapsed); got != LevelLapsed {
		t.Errorf("Worse(notRecorded, lapsed) = %s", got)
	}
	if got := Worse("", LevelInDate); got != LevelInDate {
		t.Errorf("Worse with no level yet = %s", got)
	}
}

func TestTiersNormaliseSortsWidestFirst(t *testing.T) {
	got := Tiers{NoticeDays: 7, WarnDays: 30, UrgentDays: 90}.Normalise()
	want := Tiers{NoticeDays: 90, WarnDays: 30, UrgentDays: 7}
	if got != want {
		t.Fatalf("Normalise() = %+v, want %+v — typing the tiers in reading order must not silence the reminders", got, want)
	}
	if got := (Tiers{NoticeDays: -5, WarnDays: 999999, UrgentDays: 7}).Normalise(); got.NoticeDays != MaxTierDays || got.UrgentDays != 0 {
		t.Fatalf("Normalise() on out-of-range tiers = %+v", got)
	}
}

func TestTiersValidate(t *testing.T) {
	if err := DefaultTiers().Validate(); err != nil {
		t.Fatalf("the shipped tiers must validate: %v", err)
	}
	if err := (Tiers{NoticeDays: -1}).Validate(); err == nil {
		t.Error("a negative tier is not a number of days")
	}
	if err := (Tiers{NoticeDays: MaxTierDays + 1}).Validate(); err == nil {
		t.Error("a tier beyond the horizon must be refused")
	}
}
