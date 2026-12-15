package bis

import (
	"strings"
	"testing"
)

// ---------- helpers ----------

func testRegister(t *testing.T) *Register {
	t.Helper()
	r := New()
	r.Tiers = Tiers{NoticeDays: 90, WarnDays: 30, UrgentDays: 7}
	return r
}

func confirmed(key ParamKey, months int) Param {
	return Param{
		Key:           key,
		Months:        months,
		Source:        "clause 4 of our own licence",
		EffectiveFrom: MustParseDate("2026-04-01"),
		Confirmed:     true,
	}
}

func pick(t *testing.T, rows []Deadline, kind DeadlineKind) Deadline {
	t.Helper()
	for _, d := range rows {
		if d.Kind == kind {
			return d
		}
	}
	t.Fatalf("no %s deadline in %d rows", kind, len(rows))
	return Deadline{}
}

// ---------- licence validity ----------

func TestLicenceValidityFromTheDocumentIsNotADraft(t *testing.T) {
	r := testRegister(t)
	licence := Licence{Stage: StageGranted, CMLNumber: "CM/L-0000000", ValidUpTo: MustParseDate("2027-06-30")}
	d := pick(t, r.LicenceDeadlines(licence, MustParseDate("2027-01-01")), KindLicenceValidity)

	if d.Level != LevelInDate {
		t.Errorf("level = %s, want inDate", d.Level)
	}
	if !d.Confirmed || d.Draft {
		t.Error("a date read off the licence itself is confirmed and not a draft")
	}
	if d.Param != "" {
		t.Errorf("no parameter was involved, got %q", d.Param)
	}
	if !strings.Contains(d.From, "licence document") {
		t.Errorf("From = %q; it must say where the date came from", d.From)
	}
	if !strings.Contains(d.Says, "CM/L-0000000") || !strings.Contains(d.Says, "2027-06-30") {
		t.Errorf("Says = %q; it must name the subject and the date", d.Says)
	}
}

// A licence expiring on a weekend keeps its date and gains a plain warning. The
// tool asserts no rule about non-working days.
func TestLicenceExpiringOnAWeekend(t *testing.T) {
	r := testRegister(t)
	licence := Licence{Stage: StageGranted, CMLNumber: "CM/L-0000001", ValidUpTo: MustParseDate("2027-01-30")}
	d := pick(t, r.LicenceDeadlines(licence, MustParseDate("2027-01-20")), KindLicenceValidity)

	if d.Due.String() != "2027-01-30" {
		t.Fatalf("the deadline must not be moved off the weekend, got %s", d.Due)
	}
	if d.Weekend == "" {
		t.Fatal("a weekend deadline must carry a warning")
	}
	for _, want := range []string{"Saturday", "does not move"} {
		if !strings.Contains(d.Weekend, want) {
			t.Errorf("weekend note = %q, missing %q", d.Weekend, want)
		}
	}
	if d.Level != LevelWarn {
		t.Errorf("ten days out, with a 7-day final tier and a 30-day second tier, is warn; got %s", d.Level)
	}
	if !strings.Contains(d.Says, "Saturday") {
		t.Error("the weekend warning must reach the one-line sentence too")
	}
}

// An already-lapsed licence reads lapsed, with days elapsed, and never "0 days
// left".
func TestAlreadyLapsedLicence(t *testing.T) {
	r := testRegister(t)
	licence := Licence{Stage: StageGranted, CMLNumber: "CM/L-0000002", ValidUpTo: MustParseDate("2026-09-30")}
	d := pick(t, r.LicenceDeadlines(licence, MustParseDate("2027-01-01")), KindLicenceValidity)

	if d.Level != LevelLapsed {
		t.Fatalf("level = %s, want lapsed", d.Level)
	}
	if d.Days >= 0 {
		t.Fatalf("days = %d; a lapsed licence is a negative number of days", d.Days)
	}
	if d.Timing != "93 days overdue" {
		t.Errorf("timing = %q, want '93 days overdue'", d.Timing)
	}
	if strings.Contains(d.Says, "0 days") || strings.Contains(d.Says, "days left") {
		t.Errorf("Says = %q: a lapsed licence must never read as days left", d.Says)
	}
	if !strings.Contains(d.Says, "LAPSED") {
		t.Errorf("Says = %q must say LAPSED", d.Says)
	}
}

// A renewal applied for and not granted must not improve the status.
func TestRenewalAppliedForDoesNotImproveTheStatus(t *testing.T) {
	r := testRegister(t)
	asOf := MustParseDate("2027-01-01")

	plain := Licence{Stage: StageGranted, CMLNumber: "CM/L-0000003", ValidUpTo: MustParseDate("2026-11-30")}
	pending := plain
	pending.RenewalAppliedOn = MustParseDate("2026-10-01")

	before := pick(t, r.LicenceDeadlines(plain, asOf), KindLicenceValidity)
	after := pick(t, r.LicenceDeadlines(pending, asOf), KindLicenceValidity)

	if before.Level != LevelLapsed || after.Level != LevelLapsed {
		t.Fatalf("levels = %s / %s, both must be lapsed", before.Level, after.Level)
	}
	if before.Days != after.Days || !before.Due.Equal(after.Due) {
		t.Fatal("a pending renewal must change neither the deadline nor the day count")
	}
	if len(after.Notes) == 0 {
		t.Fatal("a pending renewal must be stated")
	}
	note := strings.Join(after.Notes, " ")
	for _, want := range []string{"2026-10-01", "does not extend"} {
		if !strings.Contains(note, want) {
			t.Errorf("note = %q, missing %q", note, want)
		}
	}
}

func TestRenewalGrantedStillNeedsTheNewValidityDate(t *testing.T) {
	r := testRegister(t)
	licence := Licence{
		Stage:            StageGranted,
		CMLNumber:        "CM/L-0000004",
		ValidUpTo:        MustParseDate("2026-11-30"),
		RenewalAppliedOn: MustParseDate("2026-10-01"),
		RenewalGrantedOn: MustParseDate("2026-11-20"),
	}
	d := pick(t, r.LicenceDeadlines(licence, MustParseDate("2027-01-01")), KindLicenceValidity)

	// The tool does NOT invent a new validity date from a grant. Until the
	// holder types the renewed licence's date in, the old one still governs.
	if d.Level != LevelLapsed {
		t.Fatalf("level = %s: a granted renewal with no new validity date cannot clear a lapse", d.Level)
	}
	if !strings.Contains(strings.Join(d.Notes, " "), "enter it above") {
		t.Errorf("notes = %v; the holder must be told to enter the renewed date", d.Notes)
	}
}

func TestAppliedForLicenceIsNotALicence(t *testing.T) {
	r := testRegister(t)
	// Even with dates typed on the row, a pending application grades as not
	// recorded, not as a valid licence.
	licence := Licence{
		Stage:     StageAppliedFor,
		AppliedOn: MustParseDate("2026-12-01"),
		ValidUpTo: MustParseDate("2029-12-31"),
	}
	rows := r.LicenceDeadlines(licence, MustParseDate("2027-01-01"))

	validity := pick(t, rows, KindLicenceValidity)
	if validity.Level != LevelNotRecorded {
		t.Fatalf("level = %s: an application is not a licence", validity.Level)
	}
	if !strings.Contains(validity.Missing, "not yet granted") {
		t.Errorf("Missing = %q", validity.Missing)
	}
	if !strings.Contains(validity.Missing, "no Standard Mark may be applied") {
		t.Errorf("Missing = %q; it must say the goods cannot be marked", validity.Missing)
	}

	fee := pick(t, rows, KindMarkingFee)
	if fee.Level != LevelNotRecorded {
		t.Errorf("marking fee on a pending application = %s, want notRecorded", fee.Level)
	}
}

func TestProjectedValidityIsDraftUntilTheFigureIsConfirmed(t *testing.T) {
	r := testRegister(t)
	licence := Licence{Stage: StageGranted, CMLNumber: "CM/L-0000005", GrantedOn: MustParseDate("2026-01-01")}

	// Set but not confirmed: the date appears and the output is DRAFT.
	r.Params[ParamLicenceValidityMonths] = Param{Key: ParamLicenceValidityMonths, Months: 24}
	d := pick(t, r.LicenceDeadlines(licence, MustParseDate("2027-01-01")), KindLicenceValidity)
	if d.Due.String() != "2027-12-31" {
		t.Fatalf("projected due = %s, want 2027-12-31", d.Due)
	}
	if !d.Draft || d.Confirmed {
		t.Fatal("a date projected from an unconfirmed figure is a DRAFT")
	}
	if d.Param != ParamLicenceValidityMonths {
		t.Errorf("the parameter must be named, got %q", d.Param)
	}
	if !strings.Contains(d.Says, "DRAFT") {
		t.Errorf("Says = %q must carry the DRAFT stamp", d.Says)
	}
	if !strings.Contains(d.From, "NOT the date printed on your licence") {
		t.Errorf("From = %q must say the date is a projection", d.From)
	}

	// Once confirmed with a source and an effective date, it stops being a draft
	// but still says it is a projection.
	r.Params[ParamLicenceValidityMonths] = confirmed(ParamLicenceValidityMonths, 24)
	d = pick(t, r.LicenceDeadlines(licence, MustParseDate("2027-01-01")), KindLicenceValidity)
	if d.Draft || !d.Confirmed {
		t.Fatal("a confirmed, sourced, dated figure clears the DRAFT stamp")
	}
	if !strings.Contains(d.From, "NOT the date printed on your licence") {
		t.Error("even confirmed, a projection must still say it is one")
	}
}

func TestLicenceWithNothingToComputeFrom(t *testing.T) {
	r := testRegister(t)
	licence := Licence{Stage: StageGranted, CMLNumber: "CM/L-0000006"}
	d := pick(t, r.LicenceDeadlines(licence, MustParseDate("2027-01-01")), KindLicenceValidity)

	if d.Level != LevelNotRecorded {
		t.Fatalf("level = %s, want notRecorded", d.Level)
	}
	if d.Missing == "" {
		t.Fatal("a not-recorded deadline must always name what is missing")
	}
	for _, want := range []string{"no validity date", "no grant date", "not set in this tool"} {
		if !strings.Contains(d.Missing, want) {
			t.Errorf("Missing = %q, missing %q", d.Missing, want)
		}
	}
	if !strings.Contains(d.Says, "not the same as being in date") {
		t.Errorf("Says = %q must refuse to read as compliant", d.Says)
	}
}

// ---------- marking fee ----------

func TestMarkingFee(t *testing.T) {
	r := testRegister(t)
	asOf := MustParseDate("2027-01-01")

	stated := Licence{Stage: StageGranted, CMLNumber: "CM/L-1", MarkingFeeNextDueOn: MustParseDate("2027-03-31")}
	d := pick(t, r.LicenceDeadlines(stated, asOf), KindMarkingFee)
	// 89 days out, inside the 90-day first reminder.
	if d.Level != LevelNotice || d.Draft {
		t.Errorf("a stated marking-fee date = %s draft=%v, want notice and no draft", d.Level, d.Draft)
	}

	// Projected from the last payment plus an unconfirmed cycle: DRAFT.
	projected := Licence{Stage: StageGranted, CMLNumber: "CM/L-2", MarkingFeeLastPaidOn: MustParseDate("2026-04-01")}
	r.Params[ParamMarkingFeeCycleMonths] = Param{Key: ParamMarkingFeeCycleMonths, Months: 12}
	d = pick(t, r.LicenceDeadlines(projected, asOf), KindMarkingFee)
	if d.Due.String() != "2027-04-01" {
		t.Errorf("projected marking fee = %s, want 2027-04-01", d.Due)
	}
	if !d.Draft {
		t.Error("projected from an unconfirmed cycle must be DRAFT")
	}

	// No stated date, no last payment: not recorded, with the reason named.
	bare := Licence{Stage: StageGranted, CMLNumber: "CM/L-3"}
	d = pick(t, r.LicenceDeadlines(bare, asOf), KindMarkingFee)
	if d.Level != LevelNotRecorded {
		t.Errorf("level = %s, want notRecorded", d.Level)
	}
	if !strings.Contains(d.Missing, "no last payment is recorded") {
		t.Errorf("Missing = %q", d.Missing)
	}

	// A cycle with no last payment to run from is still not recorded.
	r.Params[ParamMarkingFeeCycleMonths] = confirmed(ParamMarkingFeeCycleMonths, 12)
	d = pick(t, r.LicenceDeadlines(bare, asOf), KindMarkingFee)
	if d.Level != LevelNotRecorded {
		t.Errorf("a confirmed cycle with nothing to run from = %s, want notRecorded", d.Level)
	}
}

// ---------- the factory sample ----------

func TestSampleTestDueFromTheLastSample(t *testing.T) {
	r := testRegister(t)
	r.Params[ParamSampleTestMonths] = confirmed(ParamSampleTestMonths, 6)
	p := Product{ID: "sku-1", SKU: "TOY-1", SampleDrawnOn: MustParseDate("2026-08-15")}

	d := pick(t, r.ProductDeadlines(p, MustParseDate("2027-01-01")), KindSampleTest)
	if d.Due.String() != "2027-02-15" {
		t.Fatalf("next sample due = %s, want 2027-02-15", d.Due)
	}
	if d.Draft {
		t.Error("a confirmed interval is not a draft")
	}
	if !strings.Contains(d.From, "2026-08-15") {
		t.Errorf("From = %q must name the sample it ran from", d.From)
	}
	if d.Param != ParamSampleTestMonths {
		t.Errorf("the parameter must be named, got %q", d.Param)
	}
}

// A product with no testing frequency set is its own state, never "nothing due".
func TestProductWithNoTestingFrequencySet(t *testing.T) {
	r := testRegister(t) // the sample interval ships unset
	p := Product{ID: "sku-2", SKU: "TOY-2", SampleDrawnOn: MustParseDate("2026-08-15")}

	d := pick(t, r.ProductDeadlines(p, MustParseDate("2027-01-01")), KindSampleTest)
	if d.Level != LevelNotRecorded {
		t.Fatalf("level = %s, want notRecorded", d.Level)
	}
	if !d.Due.Zero() {
		t.Fatalf("no due date can be produced without an interval, got %s", d.Due)
	}
	for _, want := range []string{"2026-08-15", "no sample-testing interval is set"} {
		if !strings.Contains(d.Missing, want) {
			t.Errorf("Missing = %q, missing %q", d.Missing, want)
		}
	}
}

func TestProductWithNoSampleEverDrawn(t *testing.T) {
	r := testRegister(t)
	r.Params[ParamSampleTestMonths] = confirmed(ParamSampleTestMonths, 6)
	p := Product{ID: "sku-3", SKU: "TOY-3"}

	d := pick(t, r.ProductDeadlines(p, MustParseDate("2027-01-01")), KindSampleTest)
	if d.Level != LevelNotRecorded {
		t.Fatalf("level = %s, want notRecorded", d.Level)
	}
	if !strings.Contains(d.Missing, "no factory sample has been recorded") {
		t.Errorf("Missing = %q", d.Missing)
	}
}

func TestPerProductIntervalOverridesTheRegisterWideOne(t *testing.T) {
	r := testRegister(t)
	r.Params[ParamSampleTestMonths] = confirmed(ParamSampleTestMonths, 12)
	p := Product{
		ID:             "sku-4",
		SKU:            "STEEL-1",
		SampleDrawnOn:  MustParseDate("2026-08-15"),
		SampleInterval: confirmed(ParamSampleTestMonths, 3),
	}

	d := pick(t, r.ProductDeadlines(p, MustParseDate("2027-01-01")), KindSampleTest)
	if d.Due.String() != "2026-11-15" {
		t.Fatalf("due = %s, want 2026-11-15 from the product's own 3-month interval", d.Due)
	}
	if !strings.Contains(d.From, "set on this product") {
		t.Errorf("From = %q must say which interval was used", d.From)
	}

	// An unconfirmed product-level interval is a draft, exactly like the global.
	p.SampleInterval = Param{Key: ParamSampleTestMonths, Months: 3}
	d = pick(t, r.ProductDeadlines(p, MustParseDate("2027-01-01")), KindSampleTest)
	if !d.Draft {
		t.Error("an unconfirmed product interval must produce a DRAFT deadline")
	}
}

func TestTheLatestSampleWins(t *testing.T) {
	p := Product{
		SampleDrawnOn: MustParseDate("2026-03-01"),
		Reports: []TestReport{
			{ReportNumber: "A", SampleDrawnOn: MustParseDate("2026-09-01"), Outcome: OutcomeConforms},
			{ReportNumber: "B", SampleDrawnOn: MustParseDate("2026-06-01"), Outcome: OutcomeConforms},
		},
	}
	if got := p.LastSampleDrawn(); got.String() != "2026-09-01" {
		t.Fatalf("LastSampleDrawn = %s, want 2026-09-01", got)
	}
	// A standalone sample newer than every report still wins: it has been drawn
	// and the report has not come back.
	p.SampleDrawnOn = MustParseDate("2026-12-01")
	if got := p.LastSampleDrawn(); got.String() != "2026-12-01" {
		t.Fatalf("LastSampleDrawn = %s, want 2026-12-01", got)
	}
}

// ---------- the laboratory report ----------

// This is the line that matters most: no report recorded is NOT tests current.
func TestNoTestReportRecordedIsNotTestsCurrent(t *testing.T) {
	r := testRegister(t)
	p := Product{ID: "sku-5", SKU: "FOOTWEAR-1"}

	d := pick(t, r.ProductDeadlines(p, MustParseDate("2027-01-01")), KindTestReport)
	if d.Level != LevelNotRecorded {
		t.Fatalf("level = %s, want notRecorded", d.Level)
	}
	if d.Level == LevelInDate {
		t.Fatal("an empty report list must never grade as in date")
	}
	if !strings.Contains(d.Missing, "not the same as the testing being current") {
		t.Errorf("Missing = %q must say so in as many words", d.Missing)
	}
	if !strings.Contains(d.Says, "NOT RECORDED") {
		t.Errorf("Says = %q", d.Says)
	}
}

func TestExpiredTestReportIsLapsedNotCurrent(t *testing.T) {
	r := testRegister(t)
	p := Product{ID: "sku-6", SKU: "FOOTWEAR-2", Reports: []TestReport{{
		ReportNumber:  "LAB/2026/41",
		SampleDrawnOn: MustParseDate("2026-02-01"),
		IssuedOn:      MustParseDate("2026-02-20"),
		ValidUpTo:     MustParseDate("2026-08-19"),
		Outcome:       OutcomeConforms,
	}}}

	d := pick(t, r.ProductDeadlines(p, MustParseDate("2027-01-01")), KindTestReport)
	if d.Level != LevelLapsed {
		t.Fatalf("level = %s, want lapsed", d.Level)
	}
	if !strings.Contains(d.Timing, "overdue") {
		t.Errorf("timing = %q", d.Timing)
	}
	if d.Draft {
		t.Error("the validity date came off the report; that is not a draft")
	}
}

func TestReportsThatDoNotConformNeverCountAsCurrent(t *testing.T) {
	r := testRegister(t)
	asOf := MustParseDate("2027-01-01")

	awaited := Product{ID: "sku-7", SKU: "WIRE-1", Reports: []TestReport{{
		ReportNumber:  "LAB/2026/99",
		SampleDrawnOn: MustParseDate("2026-12-01"),
		IssuedOn:      MustParseDate("2026-12-05"),
		ValidUpTo:     MustParseDate("2028-12-05"),
		Outcome:       OutcomeAwaited,
	}}}
	d := pick(t, r.ProductDeadlines(awaited, asOf), KindTestReport)
	if d.Level != LevelNotRecorded {
		t.Fatalf("a report whose result is awaited grades %s; it must be notRecorded", d.Level)
	}
	if !strings.Contains(d.Missing, "result awaited") {
		t.Errorf("Missing = %q must name the outcome", d.Missing)
	}

	failed := awaited
	failed.Reports = []TestReport{{
		ReportNumber:  "LAB/2026/98",
		SampleDrawnOn: MustParseDate("2026-12-01"),
		IssuedOn:      MustParseDate("2026-12-05"),
		ValidUpTo:     MustParseDate("2028-12-05"),
		Outcome:       OutcomeDoesNotConform,
	}}
	d = pick(t, r.ProductDeadlines(failed, asOf), KindTestReport)
	if d.Level != LevelNotRecorded {
		t.Fatalf("a non-conforming report grades %s; it must never be in date", d.Level)
	}
	if !strings.Contains(strings.Join(d.Notes, " "), "NOT CONFORMING") {
		t.Errorf("notes = %v must say the sample did not conform", d.Notes)
	}
}

func TestANewerFailureIsCalledOutAboveAnOlderPass(t *testing.T) {
	r := testRegister(t)
	p := Product{ID: "sku-8", SKU: "FASTENER-1", Reports: []TestReport{
		{ReportNumber: "OLD", SampleDrawnOn: MustParseDate("2026-05-01"), IssuedOn: MustParseDate("2026-05-10"), ValidUpTo: MustParseDate("2027-05-09"), Outcome: OutcomeConforms},
		{ReportNumber: "NEW", SampleDrawnOn: MustParseDate("2026-11-01"), IssuedOn: MustParseDate("2026-11-10"), Outcome: OutcomeDoesNotConform},
	}}
	p.canonicalise()

	d := pick(t, r.ProductDeadlines(p, MustParseDate("2027-01-01")), KindTestReport)
	note := strings.Join(d.Notes, " ")
	if !strings.Contains(note, "NOT CONFORMING") || !strings.Contains(note, "2026-11-01") {
		t.Fatalf("notes = %v; a newer failure must be called out beside the older pass", d.Notes)
	}
}

func TestReportWithNoValidityAndNoParameterIsNotRecorded(t *testing.T) {
	r := testRegister(t)
	p := Product{ID: "sku-9", SKU: "KITCHEN-1", Reports: []TestReport{{
		ReportNumber:  "LAB/2026/7",
		SampleDrawnOn: MustParseDate("2026-06-01"),
		IssuedOn:      MustParseDate("2026-06-20"),
		Outcome:       OutcomeConforms,
	}}}

	d := pick(t, r.ProductDeadlines(p, MustParseDate("2027-01-01")), KindTestReport)
	if d.Level != LevelNotRecorded {
		t.Fatalf("level = %s: with no validity on the report and no period set, nothing can be said", d.Level)
	}
	if !strings.Contains(d.Missing, "no test-report validity period is set") {
		t.Errorf("Missing = %q", d.Missing)
	}

	// With a period set but unconfirmed, a date appears and it is a draft.
	r.Params[ParamTestReportValidMonths] = Param{Key: ParamTestReportValidMonths, Months: 12}
	d = pick(t, r.ProductDeadlines(p, MustParseDate("2027-01-01")), KindTestReport)
	if d.Due.String() != "2027-06-19" {
		t.Fatalf("projected report validity = %s, want 2027-06-19", d.Due)
	}
	if !d.Draft {
		t.Error("projected from an unconfirmed period must be DRAFT")
	}
}

// ---------- the board ----------

func TestAlertsSortWorstFirst(t *testing.T) {
	r := testRegister(t)
	mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-OK", ValidUpTo: MustParseDate("2030-01-01"), MarkingFeeNextDueOn: MustParseDate("2030-01-01")})
	mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-DEAD", ValidUpTo: MustParseDate("2026-01-01"), MarkingFeeNextDueOn: MustParseDate("2030-01-01")})

	rows := r.Alerts(MustParseDate("2027-01-01"))
	if len(rows) < 4 {
		t.Fatalf("expected four deadlines across two licences, got %d", len(rows))
	}
	if rows[0].Level != LevelLapsed {
		t.Fatalf("the worst row must come first, got %s", rows[0].Level)
	}
	last := -1
	for _, row := range rows {
		if row.Level.Rank() < last {
			t.Fatalf("rows are out of order at %s (%s)", row.Subject, row.Level)
		}
		last = row.Level.Rank()
	}
}

// A forward window must still show everything that is lapsed or unknown.
func TestDueAlwaysKeepsLapsedAndNotRecorded(t *testing.T) {
	r := testRegister(t)
	mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-DEAD", ValidUpTo: MustParseDate("2026-01-01")})
	mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-FAR", ValidUpTo: MustParseDate("2031-01-01"), MarkingFeeNextDueOn: MustParseDate("2031-01-01")})

	rows := r.Due(MustParseDate("2027-01-01"), 7)
	var lapsed, notRecorded, far int
	for _, row := range rows {
		switch row.Level {
		case LevelLapsed:
			lapsed++
		case LevelNotRecorded:
			notRecorded++
		case LevelInDate:
			far++
		}
	}
	if lapsed == 0 {
		t.Error("a seven-day window must still carry the lapsed licence")
	}
	if notRecorded == 0 {
		t.Error("a seven-day window must still carry the record nobody entered")
	}
	if far != 0 {
		t.Errorf("%d rows four years out leaked into a seven-day window", far)
	}
}

func TestEveryNotRecordedDeadlineNamesWhatIsMissing(t *testing.T) {
	r := testRegister(t)
	mustPutLicence(t, r, Licence{Stage: StageAppliedFor, AppliedOn: MustParseDate("2026-12-01")})
	mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-BARE"})
	mustPutProduct(t, r, Product{SKU: "BARE-1"})

	for _, d := range r.Alerts(MustParseDate("2027-01-01")) {
		if d.Level != LevelNotRecorded {
			continue
		}
		if strings.TrimSpace(d.Missing) == "" {
			t.Errorf("%s / %s is notRecorded with nothing said about why", d.Subject, d.Kind)
		}
		if strings.TrimSpace(d.From) == "" {
			t.Errorf("%s / %s has no provenance line", d.Subject, d.Kind)
		}
		if d.Days != 0 || !d.Due.Zero() {
			t.Errorf("%s / %s invented a date or a day count", d.Subject, d.Kind)
		}
	}
}

// Every deadline on the board states its date, its provenance and whether the
// figure behind it is confirmed. No bare verdicts.
func TestEveryDeadlineShowsItsWorkings(t *testing.T) {
	r := testRegister(t)
	r.Params[ParamSampleTestMonths] = Param{Key: ParamSampleTestMonths, Months: 6}
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-X", ValidUpTo: MustParseDate("2027-03-31"), MarkingFeeLastPaidOn: MustParseDate("2026-04-01")})
	mustPutProduct(t, r, Product{SKU: "X-1", ISStandard: "as stated on our licence", LicenceID: licence.ID, SampleDrawnOn: MustParseDate("2026-08-01")})

	for _, d := range r.Alerts(MustParseDate("2027-01-01")) {
		if d.What == "" || d.Subject == "" {
			t.Errorf("a deadline with no name or subject: %+v", d)
		}
		if strings.TrimSpace(d.From) == "" {
			t.Errorf("%s / %s does not say what it was computed from", d.Subject, d.Kind)
		}
		// Where a date is shown, Draft is exactly the negation of Confirmed:
		// that is what makes an unconfirmed figure structurally blocking. Where
		// no date is shown, nothing is confirmed and nothing is a draft — the
		// row is NOT RECORDED, which is the louder state.
		if !d.Due.Zero() && d.Draft == d.Confirmed {
			t.Errorf("%s / %s has draft=%v and confirmed=%v", d.Subject, d.Kind, d.Draft, d.Confirmed)
		}
		if d.Due.Zero() && (d.Draft || d.Confirmed) {
			t.Errorf("a not-recorded %s on %s is neither draft nor confirmed; got draft=%v confirmed=%v", d.Kind, d.Subject, d.Draft, d.Confirmed)
		}
	}
}
