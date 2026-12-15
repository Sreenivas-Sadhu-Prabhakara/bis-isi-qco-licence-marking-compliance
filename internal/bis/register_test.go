package bis

import (
	"encoding/json"
	"strings"
	"testing"
)

func mustPutLicence(t *testing.T, r *Register, in Licence) Licence {
	t.Helper()
	saved, err := r.PutLicence(in)
	if err != nil {
		t.Fatalf("PutLicence(%+v): %v", in, err)
	}
	return saved
}

func mustPutProduct(t *testing.T, r *Register, in Product) Product {
	t.Helper()
	saved, err := r.PutProduct(in)
	if err != nil {
		t.Fatalf("PutProduct(%+v): %v", in, err)
	}
	return saved
}

// Nothing is seeded. An empty register holds no standards, no orders and no
// figures, because a seeded value in this domain is one somebody certifies
// against.
func TestNewRegisterSeedsNothing(t *testing.T) {
	r := New()
	if len(r.Licences) != 0 || len(r.Products) != 0 {
		t.Fatal("a new register must be empty")
	}
	if r.Params.AllConfirmed() {
		t.Fatal("a new register's parameters must all be unconfirmed")
	}
	for _, key := range AllParamKeys() {
		if r.Params.Get(key).Set() {
			t.Errorf("%s arrives with a value", key)
		}
	}
	// The serialised shipped state must round-trip to the same empty register:
	// nothing is hiding in a default that a reload would turn into a figure.
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	back := New()
	if err := json.Unmarshal(raw, back); err != nil {
		t.Fatal(err)
	}
	back.Normalise()
	if back.Params.AllConfirmed() || len(back.Licences) != 0 || len(back.Products) != 0 {
		t.Fatalf("the shipped state did not round-trip empty: %s", raw)
	}
}

func TestPutLicenceAssignsAnIDAndUpdatesInPlace(t *testing.T) {
	r := New()
	first := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", ValidUpTo: MustParseDate("2028-01-01")})
	if first.ID == "" {
		t.Fatal("a new licence needs a reference")
	}
	second := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-2", ValidUpTo: MustParseDate("2029-01-01")})
	if second.ID == first.ID {
		t.Fatal("two licences must not share a reference")
	}
	first.CMLNumber = "CM/L-1-REISSUED"
	if _, err := r.PutLicence(first); err != nil {
		t.Fatal(err)
	}
	if len(r.Licences) != 2 {
		t.Fatalf("editing a licence added a row: %d", len(r.Licences))
	}
	got, ok := r.FindLicence(first.ID)
	if !ok || got.CMLNumber != "CM/L-1-REISSUED" {
		t.Fatalf("the edit did not land: %+v", got)
	}
	if _, err := r.PutLicence(Licence{ID: "lic-999", Stage: StageGranted, CMLNumber: "X"}); err == nil {
		t.Error("editing a licence that is not on the register must fail")
	}
}

func TestLicenceValidation(t *testing.T) {
	r := New()
	cases := []struct {
		name string
		in   Licence
	}{
		{"granted with nothing on it", Licence{Stage: StageGranted}},
		{"valid before granted", Licence{Stage: StageGranted, CMLNumber: "X", GrantedOn: MustParseDate("2027-01-01"), ValidUpTo: MustParseDate("2026-01-01")}},
		{"renewal granted with no application", Licence{Stage: StageGranted, CMLNumber: "X", ValidUpTo: MustParseDate("2028-01-01"), RenewalGrantedOn: MustParseDate("2027-01-01")}},
		{"renewal granted before applied", Licence{Stage: StageGranted, CMLNumber: "X", ValidUpTo: MustParseDate("2028-01-01"), RenewalAppliedOn: MustParseDate("2027-06-01"), RenewalGrantedOn: MustParseDate("2027-01-01")}},
		{"a year nobody meant", Licence{Stage: StageGranted, CMLNumber: "X", ValidUpTo: NewDate(226, 1, 1)}},
	}
	for _, c := range cases {
		if _, err := r.PutLicence(c.in); err == nil {
			t.Errorf("%s was accepted", c.name)
		}
	}
	// An application with no number and no dates is legitimate.
	if _, err := r.PutLicence(Licence{Stage: StageAppliedFor, AppliedOn: MustParseDate("2026-12-01")}); err != nil {
		t.Errorf("a pending application must be recordable: %v", err)
	}
}

func TestProductMustPointAtALicenceThatExists(t *testing.T) {
	r := New()
	if _, err := r.PutProduct(Product{SKU: "A", LicenceID: "lic-nope"}); err == nil {
		t.Fatal("a product linked to a licence that is not on the register must be refused")
	}
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", ValidUpTo: MustParseDate("2028-01-01")})
	if _, err := r.PutProduct(Product{SKU: "A", LicenceID: licence.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutProduct(Product{}); err == nil {
		t.Error("a product with neither an SKU nor a name must be refused")
	}
}

// Deleting a licence leaves the product's link dangling ON PURPOSE, so the
// product reports loudly instead of looking like one that never needed a
// licence.
func TestDeletingALicenceLeavesTheLinkVisible(t *testing.T) {
	r := New()
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", ValidUpTo: MustParseDate("2028-01-01")})
	product := mustPutProduct(t, r, Product{SKU: "A", LicenceID: licence.ID})

	if !r.RemoveLicence(licence.ID) {
		t.Fatal("the licence should have been removed")
	}
	if r.RemoveLicence(licence.ID) {
		t.Fatal("removing it twice must report false")
	}
	after, _ := r.FindProduct(product.ID)
	if after.LicenceID != licence.ID {
		t.Fatal("the dangling link must be kept, not cleared")
	}
	status := r.ProductStatusOf(after, MustParseDate("2027-01-01"))
	if !status.LicenceMissing {
		t.Fatal("the product must report that its licence is gone")
	}
	if status.LicenceCaptured {
		t.Fatal("a product whose licence has gone has no licence captured")
	}
}

// An outcome the tool does not know becomes NOT RECORDED, never a pass.
func TestUnknownOutcomeIsRefusedAndNeverCoercedToAPass(t *testing.T) {
	if _, err := ParseOutcome("— select one —"); err == nil {
		t.Error("a select element's own label text must be refused, not stored")
	}
	if _, err := ParseOutcome("PASS"); err == nil {
		t.Error("an outcome the tool does not know must be refused")
	}
	for _, good := range []string{"conforms", "doesNotConform", "awaited", ""} {
		if _, err := ParseOutcome(good); err != nil {
			t.Errorf("ParseOutcome(%q): %v", good, err)
		}
	}

	// On the way in from a hand-edited data file, an unknown outcome is coerced
	// DOWN to not-recorded rather than up to a pass.
	p := Product{SKU: "A", Reports: []TestReport{{ReportNumber: "R", Outcome: Outcome("passed, probably")}}}
	p.canonicalise()
	if p.Reports[0].Outcome != OutcomeNotRecorded {
		t.Fatalf("an unrecognised outcome became %q", p.Reports[0].Outcome)
	}
	if _, ok := p.NewestConformingReport(); ok {
		t.Fatal("an unrecognised outcome must not count as conforming")
	}
}

func TestUnknownStageIsRefused(t *testing.T) {
	if _, err := ParseStage("— choose —"); err == nil {
		t.Error("an unknown stage must be refused at the boundary")
	}
	if got, err := ParseStage(""); err != nil || got != StageGranted {
		t.Errorf("an empty stage defaults to granted, got %q / %v", got, err)
	}
}

func TestReportsAreHeldNewestFirstAndSurviveAProductEdit(t *testing.T) {
	r := New()
	product := mustPutProduct(t, r, Product{SKU: "A"})
	for _, rep := range []TestReport{
		{ReportNumber: "OLD", SampleDrawnOn: MustParseDate("2026-01-01"), IssuedOn: MustParseDate("2026-01-10"), Outcome: OutcomeConforms},
		{ReportNumber: "NEW", SampleDrawnOn: MustParseDate("2026-09-01"), IssuedOn: MustParseDate("2026-09-10"), Outcome: OutcomeConforms},
		{ReportNumber: "MID", SampleDrawnOn: MustParseDate("2026-05-01"), IssuedOn: MustParseDate("2026-05-10"), Outcome: OutcomeConforms},
	} {
		if _, err := r.AddReport(product.ID, rep); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := r.FindProduct(product.ID)
	if len(got.Reports) != 3 {
		t.Fatalf("expected three reports, got %d", len(got.Reports))
	}
	if got.Reports[0].ReportNumber != "NEW" || got.Reports[2].ReportNumber != "OLD" {
		t.Fatalf("reports are not newest first: %v", []string{got.Reports[0].ReportNumber, got.Reports[1].ReportNumber, got.Reports[2].ReportNumber})
	}

	// Editing the product's details must not drop its laboratory history.
	got.Name = "renamed"
	if _, err := r.PutProduct(Product{ID: got.ID, SKU: got.SKU, Name: "renamed"}); err != nil {
		t.Fatal(err)
	}
	after, _ := r.FindProduct(got.ID)
	if len(after.Reports) != 3 {
		t.Fatalf("editing the product dropped its reports: %d left", len(after.Reports))
	}
}

func TestAddAndRemoveReport(t *testing.T) {
	r := New()
	product := mustPutProduct(t, r, Product{SKU: "A"})
	if _, err := r.AddReport("sku-nope", TestReport{ReportNumber: "R"}); err == nil {
		t.Error("a report against a product that is not there must fail")
	}
	if _, err := r.AddReport(product.ID, TestReport{}); err == nil {
		t.Error("an empty report must be refused")
	}
	if _, err := r.AddReport(product.ID, TestReport{
		ReportNumber:  "R",
		SampleDrawnOn: MustParseDate("2026-06-01"),
		IssuedOn:      MustParseDate("2026-05-01"),
	}); err == nil {
		t.Error("a report dated before its own sample must be refused")
	}
	if _, err := r.AddReport(product.ID, TestReport{ReportNumber: "R", IssuedOn: MustParseDate("2026-06-01"), Outcome: OutcomeConforms}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RemoveReport(product.ID, 5); err == nil {
		t.Error("removing a report that is not there must fail")
	}
	if _, err := r.RemoveReport(product.ID, 0); err != nil {
		t.Fatal(err)
	}
	after, _ := r.FindProduct(product.ID)
	if len(after.Reports) != 0 {
		t.Fatalf("the report was not removed: %d left", len(after.Reports))
	}
}

func TestNormaliseSurvivesAHandEditedFile(t *testing.T) {
	r := &Register{
		Tiers: Tiers{NoticeDays: 7, WarnDays: 30, UrgentDays: 90},
		Licences: []Licence{
			{ID: "lic-1", Stage: "nonsense", CMLNumber: "  CM/L-1  "},
			{ID: "lic-1", CMLNumber: "a duplicate reference"},
			{ID: "", CMLNumber: "no reference at all"},
		},
		Products: []Product{
			{ID: "sku-1", SKU: strings.Repeat("x", MaxTextLen+40)},
			{ID: "sku-1", SKU: "duplicate"},
		},
		NextID: 0,
	}
	r.Normalise()

	if len(r.Licences) != 1 {
		t.Fatalf("expected the duplicates and the unreferenced row to go, got %d", len(r.Licences))
	}
	if r.Licences[0].CMLNumber != "CM/L-1" {
		t.Errorf("the number was not trimmed: %q", r.Licences[0].CMLNumber)
	}
	if r.Licences[0].Stage != StageGranted {
		t.Errorf("an unknown stage became %q", r.Licences[0].Stage)
	}
	if len(r.Products) != 1 || len(r.Products[0].SKU) > MaxTextLen {
		t.Errorf("the product rows were not tidied: %d rows, SKU %d chars", len(r.Products), len(r.Products[0].SKU))
	}
	if r.Tiers.NoticeDays != 90 {
		t.Errorf("the tiers were not sorted: %+v", r.Tiers)
	}
	if r.NextID < 1 {
		t.Error("NextID must be repaired")
	}
	if r.Params == nil || r.Params.AllConfirmed() {
		t.Error("a file with no params block must get the empty, unconfirmed set")
	}
}

func TestLabels(t *testing.T) {
	if got := (Licence{ID: "lic-1"}).LicenceLabel(); !strings.Contains(got, "no number recorded") {
		t.Errorf("a licence with no number must say so: %q", got)
	}
	if got := (Licence{ID: "lic-1", Scheme: "Scheme shown on our licence"}).LicenceLabel(); !strings.Contains(got, "no number recorded") {
		t.Errorf("%q", got)
	}
	if got := (Licence{CMLNumber: "CM/L-1"}).LicenceLabel(); got != "CM/L-1" {
		t.Errorf("%q", got)
	}
	if got := (Product{ID: "sku-1"}).ProductLabel(); got != "product sku-1" {
		t.Errorf("%q", got)
	}
	if got := (Product{SKU: "A", Name: "B"}).ProductLabel(); got != "A — B" {
		t.Errorf("%q", got)
	}
}
