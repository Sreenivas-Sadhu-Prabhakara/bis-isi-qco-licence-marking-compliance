package bis

import (
	"fmt"
	"sort"
)

// Level is how one deadline stands on one day.
//
// LevelNotRecorded is the one that matters. A licence with no validity date
// entered, a product with no sample ever drawn, a lab report with no expiry on
// it: none of those is "in date", and none of them is "nothing due". They are
// UNKNOWN, they are their own level, they carry their own count in every
// roll-up, and they never read as a clear result. A lapsed laboratory report
// that renders as compliant is how goods become unsellable, and the shape of
// that bug is an absent record being quietly counted as a good one.
type Level string

const (
	LevelNotRecorded Level = "notRecorded"
	LevelLapsed      Level = "lapsed"
	LevelUrgent      Level = "urgent"
	LevelWarn        Level = "warn"
	LevelNotice      Level = "notice"
	LevelInDate      Level = "inDate"
)

// Label is the operator-facing wording for a level.
func (l Level) Label() string {
	switch l {
	case LevelNotRecorded:
		return "not recorded"
	case LevelLapsed:
		return "lapsed"
	case LevelUrgent:
		return "due now"
	case LevelWarn:
		return "due soon"
	case LevelNotice:
		return "coming up"
	case LevelInDate:
		return "in date"
	default:
		return string(l)
	}
}

// Colour maps a level onto the interface's traffic lights. "not recorded" is
// amber, not grey: grey reads as "nothing to do here", which is exactly the
// wrong thing for a record nobody has entered.
func (l Level) Colour() string {
	switch l {
	case LevelLapsed, LevelUrgent:
		return "red"
	case LevelWarn, LevelNotice, LevelNotRecorded:
		return "amber"
	case LevelInDate:
		return "green"
	default:
		return "amber"
	}
}

// NeedsAction reports whether the holder has to do something. Not-recorded does.
func (l Level) NeedsAction() bool { return l != LevelInDate }

// Rank orders a list worst first. Not-recorded ranks above "due soon", because
// not knowing whether a licence is valid is worse than knowing it expires in
// three weeks.
func (l Level) Rank() int {
	switch l {
	case LevelLapsed:
		return 0
	case LevelNotRecorded:
		return 1
	case LevelUrgent:
		return 2
	case LevelWarn:
		return 3
	case LevelNotice:
		return 4
	case LevelInDate:
		return 5
	default:
		return 6
	}
}

// Worse returns the worse of two levels, used to roll a product's deadlines up
// into one headline without ever letting a good one mask a bad one.
func Worse(a, b Level) Level {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	if a.Rank() <= b.Rank() {
		return a
	}
	return b
}

// Tiers are the escalating reminder thresholds, in days before a deadline. The
// defaults are ninety, thirty and seven days: far enough out that a renewal
// application or a laboratory booking can still be made calmly, the last
// comfortable moment, and an emergency.
//
// These are THIS TOOL'S OWN convention. No scheme requires them and none is
// asserted here. The operator sets their own.
type Tiers struct {
	NoticeDays int `json:"noticeDays"`
	WarnDays   int `json:"warnDays"`
	UrgentDays int `json:"urgentDays"`
}

// The shipped reminder tiers, in days before a deadline.
const (
	DefaultNoticeDays = 90
	DefaultWarnDays   = 30
	DefaultUrgentDays = 7
	// MaxTierDays caps a tier so a mistyped figure cannot swallow the board.
	MaxTierDays = 3650
)

// DefaultTiers is 90, 30 and 7 days.
func DefaultTiers() Tiers {
	return Tiers{NoticeDays: DefaultNoticeDays, WarnDays: DefaultWarnDays, UrgentDays: DefaultUrgentDays}
}

// Validate rejects a tier set that cannot mean anything.
func (t Tiers) Validate() error {
	for _, n := range []struct {
		label string
		days  int
	}{
		{"first reminder", t.NoticeDays},
		{"second reminder", t.WarnDays},
		{"final reminder", t.UrgentDays},
	} {
		if n.days < 0 {
			return fmt.Errorf("the %s cannot be a negative number of days", n.label)
		}
		if n.days > MaxTierDays {
			return fmt.Errorf("the %s at %d days is further ahead than this tool will look (%d days)", n.label, n.days, MaxTierDays)
		}
	}
	return nil
}

// Normalise sorts the three tiers so the earliest reminder is always the widest.
// An operator who typed 7, 30, 90 in the order they read them meant the same
// thing as 90, 30, 7, and a board that silently never fired a reminder because
// of it would be the worst kind of bug.
func (t Tiers) Normalise() Tiers {
	days := []int{t.NoticeDays, t.WarnDays, t.UrgentDays}
	for i := range days {
		if days[i] < 0 {
			days[i] = 0
		}
		if days[i] > MaxTierDays {
			days[i] = MaxTierDays
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(days)))
	return Tiers{NoticeDays: days[0], WarnDays: days[1], UrgentDays: days[2]}
}

// Days lists the tiers widest first, for the interface to print.
func (t Tiers) Days() []int {
	n := t.Normalise()
	return []int{n.NoticeDays, n.WarnDays, n.UrgentDays}
}

// LevelOn grades a date that IS recorded, as of a day.
//
// A licence or a report is good through the whole of its last day — one that
// says "valid up to 31 December" is good on the 31st — so that day reads nought
// days left and is not yet lapsed. It lapses on the following day.
//
// Callers must not pass a zero date: a date that was never recorded is
// LevelNotRecorded, and the caller knows why it is missing in a way this
// function cannot. Passing one here is a programming error, and the guard
// returns LevelNotRecorded rather than inventing a day count.
func LevelOn(deadline, asOf Date, tiers Tiers) (Level, int) {
	if deadline.Zero() {
		return LevelNotRecorded, 0
	}
	t := tiers.Normalise()
	left := DaysBetween(asOf, deadline)
	switch {
	case left < 0:
		return LevelLapsed, left
	case left <= t.UrgentDays:
		return LevelUrgent, left
	case left <= t.WarnDays:
		return LevelWarn, left
	case left <= t.NoticeDays:
		return LevelNotice, left
	default:
		return LevelInDate, left
	}
}

// Timing is the day-count sentence for a deadline, written so that a lapsed one
// can never read as "0 days left".
func Timing(level Level, days int) string {
	switch level {
	case LevelNotRecorded:
		return "no date recorded"
	case LevelLapsed:
		return plural(-days, "day", "days") + " overdue"
	case LevelInDate, LevelNotice, LevelWarn, LevelUrgent:
		if days == 0 {
			return "last day is today"
		}
		return plural(days, "day", "days") + " left"
	default:
		return ""
	}
}
