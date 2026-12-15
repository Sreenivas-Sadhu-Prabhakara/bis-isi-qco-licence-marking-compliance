package bis

import (
	"encoding/csv"
	"regexp"
	"strings"
	"testing"
)

func readCSV(t *testing.T, body string) [][]string {
	t.Helper()
	reader := csv.NewReader(strings.NewReader(body))
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("the file this tool wrote does not parse as CSV: %v\n%s", err, body)
	}
	return rows
}

func TestScheduleCarriesTheDraftBannerAndItsOwnLayoutNotice(t *testing.T) {
	r := testRegister(t)
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", GrantedOn: MustParseDate("2026-01-01"), MarkingFeeNextDueOn: MustParseDate("2028-01-01")})
	mustPutProduct(t, r, Product{SKU: "A", LicenceID: licence.ID})
	if err := r.SetParam(Param{Key: ParamLicenceValidityMonths, Months: 24}); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	if err := WriteScheduleCSV(&out, r, MustParseDate("2027-01-01")); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	rows := readCSV(t, body)
	if len(rows) < 4 {
		t.Fatalf("expected a banner, an as-of line, a header and rows; got %d", len(rows))
	}
	if !strings.HasPrefix(rows[0][0], "DRAFT.") {
		t.Errorf("the first row must carry the DRAFT stamp: %q", rows[0][0])
	}
	if !strings.Contains(rows[0][0], "not a prescribed form") {
		t.Errorf("the banner must say this is the tool's own layout: %q", rows[0][0])
	}
	if !strings.Contains(rows[1][0], "NOT in date") {
		t.Errorf("the as-of row must explain the notRecorded rows: %q", rows[1][0])
	}

	// The provenance columns have to be there, because a schedule without them
	// is a list of dates nobody can check.
	header := strings.Join(rows[2], ",")
	for _, want := range []string{"computedFrom", "parameter", "parameterConfirmed", "draft", "missing"} {
		if !strings.Contains(header, want) {
			t.Errorf("header = %q, missing column %q", header, want)
		}
	}
}

func TestScheduleIncludesTheGapsAndTheNotRecordedRows(t *testing.T) {
	r := testRegister(t)
	mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-BARE"})
	mustPutProduct(t, r, Product{SKU: "A"})

	var out strings.Builder
	if err := WriteScheduleCSV(&out, r, MustParseDate("2027-01-01")); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	if !strings.Contains(body, "notRecorded") {
		t.Error("the unknowns must appear in the export, not be filtered out of it")
	}
	if !strings.Contains(body, "What this tool does NOT know about your register") {
		t.Error("the gaps section must appear: a schedule of only the known dates is the document that misleads")
	}
	if !strings.Contains(body, "no licence captured") {
		t.Error("the product with no licence must be in the gaps")
	}
	readCSV(t, body)
}

func TestScheduleWithNoDraftHasNoDraftBanner(t *testing.T) {
	r := testRegister(t)
	mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", ValidUpTo: MustParseDate("2029-01-01"), MarkingFeeNextDueOn: MustParseDate("2029-06-01")})

	var out strings.Builder
	if err := WriteScheduleCSV(&out, r, MustParseDate("2027-01-01")); err != nil {
		t.Fatal(err)
	}
	rows := readCSV(t, out.String())
	if strings.HasPrefix(rows[0][0], "DRAFT.") {
		t.Errorf("nothing here was projected from a figure, so there is no draft: %q", rows[0][0])
	}
	if !strings.Contains(rows[0][0], "submitted nowhere") {
		t.Errorf("the banner must still be there: %q", rows[0][0])
	}
}

func TestScheduleNeverPrintsZeroDaysLeftForALapsedRow(t *testing.T) {
	r := testRegister(t)
	mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", ValidUpTo: MustParseDate("2026-01-01"), MarkingFeeNextDueOn: MustParseDate("2029-01-01")})

	var out strings.Builder
	if err := WriteScheduleCSV(&out, r, MustParseDate("2027-01-01")); err != nil {
		t.Fatal(err)
	}
	for _, row := range readCSV(t, out.String()) {
		if len(row) < 8 || row[5] != string(LevelLapsed) {
			continue
		}
		if row[6] == "" || !strings.Contains(row[6], "overdue") {
			t.Errorf("a lapsed row's timing = %q", row[6])
		}
		if !strings.HasPrefix(row[7], "-") {
			t.Errorf("a lapsed row's day count = %q; it must be negative", row[7])
		}
	}
}

// The template is the answer to "what shape does my data need?". It must carry
// no example values at all, because the numbers in a specimen row get copied.
func TestProductTemplateCarriesNoExampleValues(t *testing.T) {
	var out strings.Builder
	if err := WriteProductTemplateCSV(&out); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	rows := readCSV(t, body)
	if len(rows) != 3 {
		t.Fatalf("expected a notice, a header and one description row; got %d", len(rows))
	}
	if !strings.Contains(rows[0][0], "BLANK TEMPLATE") {
		t.Errorf("the first row must say it is blank: %q", rows[0][0])
	}
	if !strings.HasPrefix(rows[2][0], "DESCRIPTION ROW") {
		t.Errorf("the description row must announce itself: %q", rows[2][0])
	}

	// No Indian Standard number, no statutory order number, no month count.
	standardish := regexp.MustCompile(`(?i)\bIS[ /:-]*\d|\bS\.?O\.?\s*\d|\bIS\s*\d{3,}`)
	if m := standardish.FindString(body); m != "" {
		t.Errorf("the template looks like it contains a specimen standard or order reference: %q", m)
	}
	// "YYYY-MM-DD" is a format, not a value; a real date would be a specimen.
	datish := regexp.MustCompile(`\b(19|20)\d\d-\d\d-\d\d\b`)
	if m := datish.FindString(body); m != "" {
		t.Errorf("the template contains a specimen date: %q", m)
	}
	if !strings.Contains(body, "YYYY-MM-DD") {
		t.Error("the template must still say what date format to use")
	}
	if !strings.Contains(body, "this tool ships no figure for it") {
		t.Error("the interval column must say the tool asserts no figure")
	}
	for _, column := range []string{"isStandard", "qco", "qcoSource", "cmlNumber", "sampleIntervalSource", "sampleIntervalEffectiveFrom"} {
		if !strings.Contains(strings.Join(rows[1], ","), column) {
			t.Errorf("the template is missing the %q column", column)
		}
	}
}

func TestTemplateSaysTheToolCannotPickTheStandard(t *testing.T) {
	var out strings.Builder
	if err := WriteProductTemplateCSV(&out); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	for _, want := range []string{"holds no list of standards", "cannot work this out for you", "no licence captured"} {
		if !strings.Contains(body, want) {
			t.Errorf("the template is missing %q", want)
		}
	}
}
