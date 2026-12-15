package bis

import (
	"fmt"
	"sort"
)

// This is the alert engine, and the only place a deadline is worked out.
//
// Three rules hold everywhere in it:
//
//  1. Every deadline names the date, what the date was computed from, and
//     whether that figure is confirmed. There are no bare verdicts.
//  2. Anything derived from a parameter the operator has not confirmed is
//     DRAFT, and a summary containing one is DRAFT.
//  3. A record that is not there is NOT RECORDED. It is never "in date", never
//     "nothing due", and it carries its own count. "No test report recorded" is
//     not "tests are current".

// DeadlineKind names the four things this tool watches.
type DeadlineKind string

const (
	KindLicenceValidity DeadlineKind = "licenceValidity"
	KindMarkingFee      DeadlineKind = "markingFee"
	KindSampleTest      DeadlineKind = "sampleTest"
	KindTestReport      DeadlineKind = "testReport"
)

// What is the operator-facing name of a deadline kind.
func (k DeadlineKind) What() string {
	switch k {
	case KindLicenceValidity:
		return "BIS licence validity"
	case KindMarkingFee:
		return "marking fee"
	case KindSampleTest:
		return "next factory sample for testing"
	case KindTestReport:
		return "laboratory test report currency"
	default:
		return string(k)
	}
}

// Deadline is one dated obligation, graded as of one day, with its workings
// shown. Every field below the dates exists so that nobody has to take the
// level on trust.
type Deadline struct {
	Kind        DeadlineKind `json:"kind"`
	What        string       `json:"what"`
	SubjectKind string       `json:"subjectKind"` // "licence" or "product"
	SubjectID   string       `json:"subjectId"`
	Subject     string       `json:"subject"`

	// Due is the deadline date, or the zero date when it is not recorded.
	Due   Date  `json:"due"`
	Level Level `json:"level"`
	// Days is whole days from asOf to Due: nought on the last day itself,
	// negative once it has passed. It is only meaningful when Due is set, and
	// Timing is what the interface shows so that a lapsed deadline can never
	// read as "0 days left".
	Days   int    `json:"days"`
	Timing string `json:"timing"`

	// From is the plain-English answer to "where did this date come from?".
	From string `json:"from"`
	// Param is the scheme parameter the date was derived from, empty when the
	// date was read off a document rather than computed.
	Param ParamKey `json:"param"`
	// Confirmed is whether the figure behind the date is confirmed: true for a
	// date taken off the holder's own document, and for a parameter the operator
	// has set, sourced, dated and confirmed. False otherwise.
	Confirmed bool `json:"confirmed"`
	// Draft is set when a DATE IS SHOWN and the figure behind it is not
	// confirmed. Output carrying a draft deadline is stamped DRAFT and must not
	// be treated as a compliance position.
	//
	// A not-recorded deadline is NOT a draft: it shows no date at all, so there
	// is nothing to stamp, and marking it DRAFT alongside the genuinely
	// provisional dates would dilute the stamp until nobody read it. Not
	// recorded is its own, louder state.
	Draft bool `json:"draft"`

	// Missing names what is absent, for a not-recorded deadline. It is never
	// empty when the level is notRecorded.
	Missing string `json:"missing"`
	// Weekend warns that the date falls on a Saturday or a Sunday. This tool
	// does not move the date: no rule about non-working days is asserted.
	Weekend string `json:"weekend"`
	// Notes carry anything else the holder has to know about this deadline — a
	// renewal applied for and not granted, most importantly.
	Notes []string `json:"notes"`
	// Says is the whole thing as one sentence, for a list, an export or a print.
	Says string `json:"says"`
}

// finish fills in the derived fields. Every Deadline leaves this engine through
// it, so the invariants above are enforced in one place.
func (d *Deadline) finish(asOf Date, tiers Tiers) {
	d.What = d.Kind.What()
	if d.Notes == nil {
		d.Notes = []string{}
	}
	if d.Due.Zero() {
		d.Level = LevelNotRecorded
		d.Days = 0
		if d.Missing == "" {
			d.Missing = "no date recorded, and this tool has nothing to work one out from"
		}
	} else {
		d.Level, d.Days = LevelOn(d.Due, asOf, tiers)
		if d.Due.Weekend() {
			d.Weekend = fmt.Sprintf("%s falls on a %s. This tool does not move a deadline off a non-working day — whether yours shifts is for your scheme and your branch office to say — so plan for the office being shut.",
				d.Due, d.Due.Weekday())
		}
	}
	d.Timing = Timing(d.Level, d.Days)
	d.Draft = !d.Confirmed && !d.Due.Zero()
	d.Says = d.sentence()
}

func (d Deadline) sentence() string {
	head := fmt.Sprintf("%s — %s: ", d.Subject, d.What)
	var body string
	switch d.Level {
	case LevelNotRecorded:
		body = "NOT RECORDED. " + d.Missing + ". This is not the same as being in date, and this tool will not call it compliant."
	case LevelLapsed:
		body = fmt.Sprintf("LAPSED. The last day was %s, %s. ", d.Due, d.Timing) + "Computed from: " + d.From + "."
	default:
		body = fmt.Sprintf("%s on %s (%s). ", d.Level.Label(), d.Due, d.Timing) + "Computed from: " + d.From + "."
	}
	if d.Draft && d.Level != LevelNotRecorded {
		body += " DRAFT — the figure behind this date is not confirmed."
	}
	for _, note := range d.Notes {
		body += " " + note
	}
	if d.Weekend != "" {
		body += " " + d.Weekend
	}
	return head + body
}

// ---------- licence deadlines ----------

// LicenceDeadlines grades one licence: its validity and its marking fee.
func (r *Register) LicenceDeadlines(l Licence, asOf Date) []Deadline {
	return []Deadline{
		r.licenceValidity(l, asOf),
		r.markingFee(l, asOf),
	}
}

func (r *Register) licenceValidity(l Licence, asOf Date) Deadline {
	d := Deadline{
		Kind:        KindLicenceValidity,
		SubjectKind: "licence",
		SubjectID:   l.ID,
		Subject:     l.LicenceLabel(),
	}

	// A pending application is not a licence. It gets no validity date and no
	// reassuring level, whatever has been typed elsewhere on the row.
	if l.Stage == StageAppliedFor {
		d.Missing = "this licence is recorded as applied for and not yet granted, so there is no validity period to track and no Standard Mark may be applied under it"
		if !l.AppliedOn.Zero() {
			d.Notes = append(d.Notes, fmt.Sprintf("Applied for on %s.", l.AppliedOn))
		}
		d.From = "the stage you recorded against this licence"
		d.finish(asOf, r.Tiers)
		return d
	}

	switch {
	case !l.ValidUpTo.Zero():
		d.Due = l.ValidUpTo
		d.From = "the validity date you entered from the licence document itself"
		d.Confirmed = true
	default:
		param := r.Params.Get(ParamLicenceValidityMonths)
		if l.GrantedOn.Zero() || !param.Set() {
			d.Missing = missingValidity(l, param)
			d.From = "nothing — neither a validity date off the licence nor a grant date and validity period to project from"
			d.finish(asOf, r.Tiers)
			return d
		}
		d.Due = ValidThrough(l.GrantedOn, param.Months)
		d.Param = ParamLicenceValidityMonths
		d.Confirmed = param.Usable()
		d.From = fmt.Sprintf("projected: granted %s plus the %s — NOT the date printed on your licence. %s",
			l.GrantedOn, ParamLabel(ParamLicenceValidityMonths), param.Why())
	}

	// A renewal that has been applied for and not granted changes nothing. It is
	// stated so the holder can see where the application has got to, and it is
	// stated in terms that cannot be mistaken for an extension.
	if !l.RenewalAppliedOn.Zero() && l.RenewalGrantedOn.Zero() {
		d.Notes = append(d.Notes, fmt.Sprintf(
			"A renewal was applied for on %s and is not recorded as granted. A pending application does not extend a licence, and this tool has not treated it as one. The level above is unchanged by it.",
			l.RenewalAppliedOn))
	}
	if !l.RenewalGrantedOn.Zero() {
		d.Notes = append(d.Notes, fmt.Sprintf(
			"A renewal is recorded as granted on %s. If the renewed licence carries a later validity date, enter it above — this tool will not assume one.",
			l.RenewalGrantedOn))
	}

	d.finish(asOf, r.Tiers)
	return d
}

func missingValidity(l Licence, param Param) string {
	switch {
	case l.GrantedOn.Zero() && !param.Set():
		return "no validity date was entered from the licence, no grant date is recorded, and the licence validity period is not set in this tool"
	case l.GrantedOn.Zero():
		return "no validity date was entered from the licence and no grant date is recorded, so there is nothing to project from"
	default:
		return "no validity date was entered from the licence, and the licence validity period is not set in this tool, so the grant date on its own projects nothing"
	}
}

func (r *Register) markingFee(l Licence, asOf Date) Deadline {
	d := Deadline{
		Kind:        KindMarkingFee,
		SubjectKind: "licence",
		SubjectID:   l.ID,
		Subject:     l.LicenceLabel(),
	}

	if l.Stage == StageAppliedFor {
		d.Missing = "this licence is recorded as applied for and not yet granted, so no marking fee is being tracked against it"
		d.From = "the stage you recorded against this licence"
		d.finish(asOf, r.Tiers)
		return d
	}

	switch {
	case !l.MarkingFeeNextDueOn.Zero():
		d.Due = l.MarkingFeeNextDueOn
		d.From = "the next marking-fee date you entered from your licence or your branch office"
		d.Confirmed = true
	default:
		param := r.Params.Get(ParamMarkingFeeCycleMonths)
		if l.MarkingFeeLastPaidOn.Zero() || !param.Set() {
			switch {
			case l.MarkingFeeLastPaidOn.Zero() && !param.Set():
				d.Missing = "no next marking-fee date was entered, no last payment is recorded, and the marking-fee cycle is not set in this tool"
			case l.MarkingFeeLastPaidOn.Zero():
				d.Missing = "no next marking-fee date was entered and no last payment is recorded, so there is nothing to project from"
			default:
				d.Missing = "no next marking-fee date was entered and the marking-fee cycle is not set in this tool"
			}
			d.From = "nothing — neither a stated date nor a last payment and a cycle to project from"
			d.finish(asOf, r.Tiers)
			return d
		}
		d.Due = AddMonths(l.MarkingFeeLastPaidOn, param.Months)
		d.Param = ParamMarkingFeeCycleMonths
		d.Confirmed = param.Usable()
		d.From = fmt.Sprintf("projected: last paid %s plus the %s. %s",
			l.MarkingFeeLastPaidOn, ParamLabel(ParamMarkingFeeCycleMonths), param.Why())
	}

	d.finish(asOf, r.Tiers)
	return d
}

// ---------- product deadlines ----------

// ProductDeadlines grades one product: when its next factory sample is due, and
// whether a conforming laboratory report is current.
func (r *Register) ProductDeadlines(p Product, asOf Date) []Deadline {
	return []Deadline{
		r.sampleTest(p, asOf),
		r.testReport(p, asOf),
	}
}

// sampleInterval picks the interval to use for a product: its own if it carries
// one, otherwise the register-wide parameter. The answer carries the figure, the
// provenance sentence and whether it is confirmed.
func (r *Register) sampleInterval(p Product) (Param, string) {
	if p.SampleInterval.Set() {
		return p.SampleInterval, "the interval set on this product"
	}
	return r.Params.Get(ParamSampleTestMonths), "the register-wide " + ParamLabel(ParamSampleTestMonths)
}

func (r *Register) sampleTest(p Product, asOf Date) Deadline {
	d := Deadline{
		Kind:        KindSampleTest,
		SubjectKind: "product",
		SubjectID:   p.ID,
		Subject:     p.ProductLabel(),
	}

	last := p.LastSampleDrawn()
	param, which := r.sampleInterval(p)

	switch {
	case last.Zero() && !param.Set():
		d.Missing = "no factory sample has been recorded against this product, and no sample-testing interval is set either on the product or for the register"
		d.From = "nothing — there is no last sample and no interval"
	case last.Zero():
		d.Missing = "no factory sample has been recorded against this product, so there is nothing for the interval to run from"
		d.From = "nothing — " + which + " is set, but no sample has been drawn"
	case !param.Set():
		d.Missing = fmt.Sprintf("the last sample was drawn on %s, but no sample-testing interval is set either on this product or for the register, so no due date can be worked out", last)
		d.From = "nothing — a sample date with no interval projects nothing"
	default:
		d.Due = AddMonths(last, param.Months)
		d.Param = ParamSampleTestMonths
		d.Confirmed = param.Usable()
		d.From = fmt.Sprintf("projected: last sample drawn %s plus %s. %s", last, which, param.Why())
	}

	d.finish(asOf, r.Tiers)
	return d
}

func (r *Register) testReport(p Product, asOf Date) Deadline {
	d := Deadline{
		Kind:        KindTestReport,
		SubjectKind: "product",
		SubjectID:   p.ID,
		Subject:     p.ProductLabel(),
	}

	if len(p.Reports) == 0 {
		d.Missing = "no laboratory test report has been recorded against this product at all. That is not the same as the testing being current, and this tool will not read it that way"
		d.From = "nothing — there is no report on the register"
		d.finish(asOf, r.Tiers)
		return d
	}

	report, ok := p.NewestConformingReport()
	if !ok {
		newest, _ := p.NewestReport()
		d.Missing = fmt.Sprintf(
			"%d %s on the register and none is recorded as conforming — the most recent is recorded as %q. A report that does not record a conforming result cannot stand as evidence that this product meets its standard",
			len(p.Reports), pluralWord(len(p.Reports), "report is", "reports are"), newest.Outcome.Label())
		d.From = "the outcomes recorded against the reports held for this product"
		if newest.Outcome == OutcomeDoesNotConform {
			d.Notes = append(d.Notes, "A sample from this product is recorded as NOT CONFORMING. Marked goods from a non-conforming batch are the holder's problem to resolve with BIS, and this tool does nothing about it beyond saying so.")
		}
		d.finish(asOf, r.Tiers)
		return d
	}

	label := report.ReportNumber
	if label == "" {
		label = "the most recent conforming report"
	} else {
		label = "report " + label
	}

	switch {
	case !report.ValidUpTo.Zero():
		d.Due = report.ValidUpTo
		d.From = fmt.Sprintf("the validity date on %s", label)
		d.Confirmed = true
	default:
		param := r.Params.Get(ParamTestReportValidMonths)
		if report.IssuedOn.Zero() || !param.Set() {
			switch {
			case report.IssuedOn.Zero() && !param.Set():
				d.Missing = fmt.Sprintf("%s carries no validity date, has no report date recorded, and no test-report validity period is set in this tool", label)
			case report.IssuedOn.Zero():
				d.Missing = fmt.Sprintf("%s carries no validity date and no report date, so there is nothing to project from", label)
			default:
				d.Missing = fmt.Sprintf("%s carries no validity date, and no test-report validity period is set in this tool", label)
			}
			d.From = "nothing — the report states no validity and none can be projected"
			d.finish(asOf, r.Tiers)
			return d
		}
		d.Due = ValidThrough(report.IssuedOn, param.Months)
		d.Param = ParamTestReportValidMonths
		d.Confirmed = param.Usable()
		d.From = fmt.Sprintf("projected: %s dated %s plus the %s — the report itself states no validity. %s",
			label, report.IssuedOn, ParamLabel(ParamTestReportValidMonths), param.Why())
	}

	// A newer non-conforming report than the conforming one being relied on is
	// the single most dangerous thing on this screen, so it is said out loud.
	if newest, ok := p.NewestReport(); ok && newest.Outcome == OutcomeDoesNotConform {
		d.Notes = append(d.Notes, fmt.Sprintf(
			"WARNING: a more recent sample (drawn %s) is recorded as NOT CONFORMING. The conforming report above is older than it.", newest.SampleDrawnOn))
	}

	d.finish(asOf, r.Tiers)
	return d
}

// ---------- the board ----------

// Alerts is every deadline on the register, graded as of a day, worst first.
func (r *Register) Alerts(asOf Date) []Deadline {
	out := []Deadline{}
	for _, l := range r.Licences {
		out = append(out, r.LicenceDeadlines(l, asOf)...)
	}
	for _, p := range r.Products {
		out = append(out, r.ProductDeadlines(p, asOf)...)
	}
	SortDeadlines(out)
	return out
}

// SortDeadlines orders worst first, then soonest, then by subject, so the same
// register always reads the same way.
func SortDeadlines(rows []Deadline) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Level.Rank() != b.Level.Rank() {
			return a.Level.Rank() < b.Level.Rank()
		}
		if !a.Due.Equal(b.Due) {
			if a.Due.Zero() {
				return false
			}
			if b.Due.Zero() {
				return true
			}
			return a.Due.Before(b.Due)
		}
		if a.Subject != b.Subject {
			return a.Subject < b.Subject
		}
		return a.Kind < b.Kind
	})
}

// Due lists the deadlines falling inside a window of days from asOf, plus every
// not-recorded one — because a record nobody entered cannot be scheduled out of
// the way, and dropping it from a forward view is how it gets forgotten.
func (r *Register) Due(asOf Date, withinDays int) []Deadline {
	if withinDays < 0 {
		withinDays = 0
	}
	horizon := AddDays(asOf, withinDays)
	out := []Deadline{}
	for _, d := range r.Alerts(asOf) {
		if d.Level == LevelNotRecorded || d.Level == LevelLapsed {
			out = append(out, d)
			continue
		}
		if !d.Due.After(horizon) {
			out = append(out, d)
		}
	}
	return out
}
