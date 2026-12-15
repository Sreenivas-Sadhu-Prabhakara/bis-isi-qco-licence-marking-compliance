package bis

import (
	"regexp"
	"strings"
	"testing"
)

func TestCountGivesNotRecordedItsOwnBucket(t *testing.T) {
	rows := []Deadline{
		{Level: LevelLapsed}, {Level: LevelLapsed},
		{Level: LevelUrgent},
		{Level: LevelWarn},
		{Level: LevelNotice},
		{Level: LevelInDate}, {Level: LevelInDate},
		{Level: LevelNotRecorded}, {Level: LevelNotRecorded}, {Level: LevelNotRecorded},
	}
	got := Count(rows)
	want := Counts{Lapsed: 2, Urgent: 1, Warn: 1, Notice: 1, InDate: 2, NotRecorded: 3, Total: 10}
	if got != want {
		t.Fatalf("Count = %+v, want %+v", got, want)
	}
	// The bucket exists precisely so that nobody can arrive at "all clear" by
	// subtracting the bad ones from the total.
	if got.InDate+got.NotRecorded == got.Total {
		t.Log("in-date plus not-recorded happens to equal the total here, which is why the two are never summed")
	}
}

// A product with no licence captured can never read as in date, however good
// everything else about it looks.
func TestProductWithNoLicenceIsNeverInDate(t *testing.T) {
	r := testRegister(t)
	r.Params[ParamSampleTestMonths] = confirmed(ParamSampleTestMonths, 60)
	product := mustPutProduct(t, r, Product{
		SKU:           "TOY-1",
		Name:          "pull-along duck",
		ISStandard:    "the number printed on our licence",
		QCO:           "the order our branch office named",
		QCOSource:     "BIS branch office letter",
		SampleDrawnOn: MustParseDate("2026-12-01"),
		Reports: []TestReport{{
			ReportNumber: "LAB/1", SampleDrawnOn: MustParseDate("2026-12-01"),
			IssuedOn: MustParseDate("2026-12-10"), ValidUpTo: MustParseDate("2030-12-10"),
			Outcome: OutcomeConforms,
		}},
	})

	status := r.ProductStatusOf(product, MustParseDate("2027-01-01"))
	if status.LicenceCaptured {
		t.Fatal("no licence was linked")
	}
	if status.Worst == LevelInDate {
		t.Fatal("a product with no BIS licence captured must never roll up as in date")
	}
	if len(status.Gaps) == 0 {
		t.Fatal("the missing licence must be reported as a gap")
	}
	var found bool
	for _, g := range status.Gaps {
		if g.What == "no licence captured" {
			found = true
			if !strings.Contains(g.Says, "Standard Mark") {
				t.Errorf("the gap must say the product cannot be marked: %q", g.Says)
			}
		}
	}
	if !found {
		t.Fatalf("gaps = %+v", status.Gaps)
	}
	if !strings.Contains(status.Says, "no BIS licence is captured") {
		t.Errorf("Says = %q", status.Says)
	}
}

func TestProductWithNoStandardOrOrderIsReportedNotGuessed(t *testing.T) {
	r := testRegister(t)
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", ValidUpTo: MustParseDate("2029-01-01")})
	product := mustPutProduct(t, r, Product{SKU: "TOY-2", LicenceID: licence.ID})

	status := r.ProductStatusOf(product, MustParseDate("2027-01-01"))
	wants := map[string]bool{"no IS standard recorded": false, "no Quality Control Order recorded": false}
	for _, g := range status.Gaps {
		if _, ok := wants[g.What]; ok {
			wants[g.What] = true
		}
	}
	for what, found := range wants {
		if !found {
			t.Errorf("%q was not reported as a gap: %+v", what, status.Gaps)
		}
	}
	for _, g := range status.Gaps {
		if g.What == "no IS standard recorded" && !strings.Contains(g.Says, "cannot work out which standard applies") {
			t.Errorf("the gap must say the tool does not make this determination: %q", g.Says)
		}
	}
}

func TestAQCOWithNoSourceIsItsOwnGap(t *testing.T) {
	r := testRegister(t)
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", ValidUpTo: MustParseDate("2029-01-01")})
	product := mustPutProduct(t, r, Product{SKU: "TOY-3", LicenceID: licence.ID, ISStandard: "as on our licence", QCO: "the order we were told about"})

	status := r.ProductStatusOf(product, MustParseDate("2027-01-01"))
	var found bool
	for _, g := range status.Gaps {
		if g.What == "no source for the Quality Control Order" {
			found = true
		}
	}
	if !found {
		t.Fatalf("an order recorded with nobody behind it must be flagged: %+v", status.Gaps)
	}
}

// A product whose only report is awaited counts in the no-conforming-report
// headcount, which is the figure that must never read as zero problems.
func TestProductsWithoutAConformingReportAreCounted(t *testing.T) {
	r := testRegister(t)
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", ValidUpTo: MustParseDate("2029-01-01"), MarkingFeeNextDueOn: MustParseDate("2029-01-01")})

	mustPutProduct(t, r, Product{SKU: "A", LicenceID: licence.ID}) // no reports at all
	awaiting := mustPutProduct(t, r, Product{SKU: "B", LicenceID: licence.ID})
	if _, err := r.AddReport(awaiting.ID, TestReport{ReportNumber: "R", IssuedOn: MustParseDate("2026-12-01"), SampleDrawnOn: MustParseDate("2026-11-20"), Outcome: OutcomeAwaited}); err != nil {
		t.Fatal(err)
	}
	passing := mustPutProduct(t, r, Product{SKU: "C", LicenceID: licence.ID})
	if _, err := r.AddReport(passing.ID, TestReport{ReportNumber: "R2", IssuedOn: MustParseDate("2026-12-01"), SampleDrawnOn: MustParseDate("2026-11-20"), ValidUpTo: MustParseDate("2029-12-01"), Outcome: OutcomeConforms}); err != nil {
		t.Fatal(err)
	}

	summary := r.Summarise(MustParseDate("2027-01-01"))
	if summary.ProductsNoTestReport != 2 {
		t.Fatalf("ProductsNoTestReport = %d, want 2 (no report at all, and one awaiting a result)", summary.ProductsNoTestReport)
	}
	if !strings.Contains(summary.Headline, "no conforming laboratory report") {
		t.Errorf("the headline must name the products with no conforming report: %q", summary.Headline)
	}
}

func TestSummaryHeadlineNamesTheUnknowns(t *testing.T) {
	r := testRegister(t)
	mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-BARE"})
	mustPutProduct(t, r, Product{SKU: "A"})

	summary := r.Summarise(MustParseDate("2027-01-01"))
	if summary.Counts.NotRecorded == 0 {
		t.Fatal("this register is almost all unknowns")
	}
	for _, want := range []string{"NOT RECORDED", "not the same as them being in order", "no BIS licence captured"} {
		if !strings.Contains(summary.Headline, want) {
			t.Errorf("headline = %q, missing %q", summary.Headline, want)
		}
	}
	if strings.Contains(summary.Headline, "all clear") {
		t.Error("nothing in this tool says all clear")
	}
}

func TestEmptyRegisterDoesNotReadAsAllClear(t *testing.T) {
	r := testRegister(t)
	summary := r.Summarise(MustParseDate("2027-01-01"))
	if summary.Counts.Total != 0 {
		t.Fatalf("an empty register has no deadlines, got %d", summary.Counts.Total)
	}
	if !strings.Contains(summary.Headline, "Nothing on the register yet") {
		t.Fatalf("an empty register must say it is empty, not that everything is fine: %q", summary.Headline)
	}
}

// The DRAFT stamp is structural: an unconfirmed figure behind any date on the
// board stamps the whole summary, and nothing but confirming it clears that.
func TestSummaryIsDraftWhileAnyFigureIsUnconfirmed(t *testing.T) {
	r := testRegister(t)
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", GrantedOn: MustParseDate("2026-01-01"), MarkingFeeNextDueOn: MustParseDate("2028-01-01")})
	mustPutProduct(t, r, Product{SKU: "A", LicenceID: licence.ID})

	// Set but unconfirmed.
	if err := r.SetParam(Param{Key: ParamLicenceValidityMonths, Months: 24}); err != nil {
		t.Fatal(err)
	}
	summary := r.Summarise(MustParseDate("2027-01-01"))
	if !summary.Draft {
		t.Fatal("a date projected from an unconfirmed figure must stamp the summary DRAFT")
	}
	if len(summary.DraftReasons) == 0 {
		t.Fatal("the DRAFT stamp must say which figure caused it")
	}
	if !strings.Contains(strings.Join(summary.DraftReasons, " "), "UNCONFIRMED") {
		t.Errorf("reasons = %v", summary.DraftReasons)
	}
	if !strings.Contains(summary.Headline, "DRAFT") {
		t.Errorf("headline = %q must carry the stamp", summary.Headline)
	}

	// Confirmed with a source and an effective date: the stamp clears.
	if err := r.SetParam(confirmed(ParamLicenceValidityMonths, 24)); err != nil {
		t.Fatal(err)
	}
	summary = r.Summarise(MustParseDate("2027-01-01"))
	if summary.Draft {
		t.Fatalf("confirming the figure must clear the stamp: %v", summary.DraftReasons)
	}
}

func TestAnUnconfirmedProductIntervalAlsoStampsTheSummary(t *testing.T) {
	r := testRegister(t)
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", ValidUpTo: MustParseDate("2029-01-01"), MarkingFeeNextDueOn: MustParseDate("2029-01-01")})
	mustPutProduct(t, r, Product{
		SKU:            "A",
		LicenceID:      licence.ID,
		SampleInterval: Param{Key: ParamSampleTestMonths, Months: 6},
	})

	summary := r.Summarise(MustParseDate("2027-01-01"))
	if !summary.Draft {
		t.Fatal("an unconfirmed interval set on a product must stamp the summary too")
	}
}

func TestGrantedLicenceWithNoNumberIsAGap(t *testing.T) {
	r := testRegister(t)
	mustPutLicence(t, r, Licence{Stage: StageGranted, GrantedOn: MustParseDate("2026-01-01"), ValidUpTo: MustParseDate("2029-01-01")})

	summary := r.Summarise(MustParseDate("2027-01-01"))
	var found bool
	for _, g := range summary.Gaps {
		if g.What == "no licence number recorded" {
			found = true
			if !strings.Contains(g.Says, "goes on the goods") {
				t.Errorf("the gap must say why the number matters: %q", g.Says)
			}
		}
	}
	if !found {
		t.Fatalf("gaps = %+v", summary.Gaps)
	}
}

func TestSummaryCountsPendingApplications(t *testing.T) {
	r := testRegister(t)
	mustPutLicence(t, r, Licence{Stage: StageAppliedFor, AppliedOn: MustParseDate("2026-11-01")})
	mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", ValidUpTo: MustParseDate("2029-01-01"), MarkingFeeNextDueOn: MustParseDate("2029-01-01")})

	summary := r.Summarise(MustParseDate("2027-01-01"))
	if summary.LicencesAppliedFor != 1 {
		t.Fatalf("LicencesAppliedFor = %d, want 1", summary.LicencesAppliedFor)
	}
	if summary.Licences != 2 {
		t.Fatalf("Licences = %d, want 2", summary.Licences)
	}
}

func TestProductsSortWorstFirst(t *testing.T) {
	r := testRegister(t)
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", ValidUpTo: MustParseDate("2029-01-01"), MarkingFeeNextDueOn: MustParseDate("2029-01-01")})
	r.Params[ParamSampleTestMonths] = confirmed(ParamSampleTestMonths, 6)

	good := mustPutProduct(t, r, Product{SKU: "ZZ-good", LicenceID: licence.ID, SampleDrawnOn: MustParseDate("2026-12-01")})
	if _, err := r.AddReport(good.ID, TestReport{ReportNumber: "R", SampleDrawnOn: MustParseDate("2026-12-01"), IssuedOn: MustParseDate("2026-12-05"), ValidUpTo: MustParseDate("2029-12-05"), Outcome: OutcomeConforms}); err != nil {
		t.Fatal(err)
	}
	mustPutProduct(t, r, Product{SKU: "AA-bad"}) // no licence at all

	summary := r.Summarise(MustParseDate("2027-01-01"))
	if len(summary.Products) != 2 {
		t.Fatalf("got %d products", len(summary.Products))
	}
	if summary.Products[0].SKU != "AA-bad" {
		t.Fatalf("the worst product must come first, got %s (%s)", summary.Products[0].SKU, summary.Products[0].Worst)
	}
}

func TestSummaryNoteDisclaimsTheDetermination(t *testing.T) {
	r := testRegister(t)
	summary := r.Summarise(MustParseDate("2027-01-01"))
	for _, want := range []string{"does not determine which Indian Standard", "makes nobody compliant"} {
		if !strings.Contains(summary.Note, want) {
			t.Errorf("Note = %q, missing %q", summary.Note, want)
		}
	}
}

// "1 1 licence and 1 1 product" shipped once, from a pluraliser that prints the
// count being handed a caller that also printed it. Every sentence this package
// builds is checked for a doubled number.
func TestNoSentenceDoublesItsOwnNumber(t *testing.T) {
	doubled := regexp.MustCompile(`\b\d+ \d+\b`)

	r := testRegister(t)
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", GrantedOn: MustParseDate("2026-01-01")})
	product := mustPutProduct(t, r, Product{SKU: "A", LicenceID: licence.ID})
	if _, err := r.AddReport(product.ID, TestReport{ReportNumber: "R", SampleDrawnOn: MustParseDate("2026-11-01"), IssuedOn: MustParseDate("2026-11-10"), Outcome: OutcomeAwaited}); err != nil {
		t.Fatal(err)
	}
	// Two licences and two products, to exercise the plural branch as well.
	mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-2", ValidUpTo: MustParseDate("2026-01-01")})
	mustPutProduct(t, r, Product{SKU: "B"})

	summary := r.Summarise(MustParseDate("2027-01-01"))
	sentences := []string{summary.Headline, summary.Note}
	for _, p := range summary.Products {
		sentences = append(sentences, p.Says)
	}
	for _, d := range summary.Alerts {
		sentences = append(sentences, d.Says, d.Missing, d.From, d.Timing, d.Weekend)
		sentences = append(sentences, d.Notes...)
	}
	for _, g := range summary.Gaps {
		sentences = append(sentences, g.Says)
	}
	for _, key := range AllParamKeys() {
		sentences = append(sentences, r.Params.Get(key).Why())
	}
	for _, s := range sentences {
		if m := doubled.FindString(s); m != "" {
			t.Errorf("%q contains the doubled number %q", s, m)
		}
	}
}
