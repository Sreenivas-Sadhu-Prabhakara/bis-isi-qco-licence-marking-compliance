package bis

import (
	"encoding/xml"
	"strings"
	"testing"
)

// flat reads all the text out of an SVG (or out of the wrapped text block) and
// squashes the line breaks, so a check can look for a whole sentence that the
// renderer has wrapped over several lines.
func flat(t *testing.T, markup string) string {
	t.Helper()
	var out strings.Builder
	decoder := xml.NewDecoder(strings.NewReader(markup))
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		if chars, ok := token.(xml.CharData); ok {
			out.Write(chars)
			out.WriteString(" ")
		}
	}
	return strings.Join(strings.Fields(out.String()), " ")
}

func flatText(block string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(block, "|", " ")), " ")
}

// The disclaimer must be INSIDE the drawing and inside the text block, so that
// copying, screenshotting or saving either one cannot separate the two.
func TestTheDisclaimerTravelsInsideEveryRepresentation(t *testing.T) {
	r := testRegister(t)
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-0000000", ValidUpTo: MustParseDate("2029-01-01")})
	product := mustPutProduct(t, r, Product{SKU: "TOY-1", Name: "duck", ISStandard: "as printed on our licence", LicenceID: licence.ID})

	mark := r.MarkFor(product)
	if mark.Disclaimer != MarkDisclaimer {
		t.Fatal("the struct must carry the disclaimer")
	}
	// Both renderers wrap the disclaimer over several lines, so the check is run
	// against the flattened text of each.
	text := flatText(mark.Text)
	svg := flat(t, mark.SVG)
	for _, phrase := range []string{"NOT THE PRESCRIBED STANDARD MARK", "WORKING REPRESENTATION"} {
		if !strings.Contains(text, phrase) {
			t.Errorf("the text block is missing %q:\n%s", phrase, mark.Text)
		}
		if !strings.Contains(svg, phrase) {
			t.Errorf("the SVG is missing %q", phrase)
		}
	}
	if !strings.Contains(mark.SVG, "<desc>") {
		t.Error("the SVG must carry the disclaimer in its description for assistive technology")
	}
	if !strings.Contains(mark.SVG, "<title>") {
		t.Error("the SVG must carry a title")
	}
	// Nothing anywhere may call the output compliant or prescribed-looking.
	lower := strings.ToLower(mark.Text + mark.SVG)
	for _, forbidden := range []string{"compliant", "approved", "certified", "official mark"} {
		if strings.Contains(lower, forbidden) {
			t.Errorf("the representation uses the word %q", forbidden)
		}
	}
}

func TestMarkSVGIsWellFormedXML(t *testing.T) {
	r := testRegister(t)
	product := mustPutProduct(t, r, Product{SKU: `TOY<&"'>`, Name: "quote & angle test", ISStandard: `IS <as printed>`})
	mark := r.MarkFor(product)

	decoder := xml.NewDecoder(strings.NewReader(mark.SVG))
	for {
		_, err := decoder.Token()
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			t.Fatalf("the SVG is not well formed: %v\n%s", err, mark.SVG)
		}
	}
	if strings.Contains(mark.SVG, `<&"'>`) {
		t.Error("the product's own characters were not escaped into the SVG")
	}
	if !strings.Contains(mark.SVG, "&lt;") || !strings.Contains(mark.SVG, "&amp;") {
		t.Error("expected escaped entities in the SVG")
	}
}

// Ready means "all three strings are present". It is not, and must never read
// as, a statement that the marking is correct.
func TestMarkIsNotReadyWhileAnythingIsMissing(t *testing.T) {
	r := testRegister(t)

	noLicence := mustPutProduct(t, r, Product{SKU: "A", ISStandard: "as printed"})
	mark := r.MarkFor(noLicence)
	if mark.Ready {
		t.Fatal("a product with no licence has no licence number to mark with")
	}
	if len(mark.Blocking) == 0 {
		t.Fatal("the blocking list must say why")
	}
	if !strings.Contains(strings.Join(mark.Blocking, " "), "not linked to a licence") {
		t.Errorf("blocking = %v", mark.Blocking)
	}
	if !strings.Contains(mark.Text, "not recorded") {
		t.Errorf("a missing string must be visible in the text block:\n%s", mark.Text)
	}
	if !strings.Contains(mark.Text, "INCOMPLETE") {
		t.Errorf("an incomplete block must say so:\n%s", mark.Text)
	}
	if !strings.Contains(flat(t, mark.SVG), "INCOMPLETE") {
		t.Error("an incomplete representation must say so inside the drawing too")
	}
}

func TestMarkRefusesAPendingApplication(t *testing.T) {
	r := testRegister(t)
	licence := mustPutLicence(t, r, Licence{Stage: StageAppliedFor, AppliedOn: MustParseDate("2026-12-01")})
	product := mustPutProduct(t, r, Product{SKU: "A", ISStandard: "as printed", LicenceID: licence.ID})

	mark := r.MarkFor(product)
	if mark.Ready {
		t.Fatal("no mark may be built on a licence that has not been granted")
	}
	if !strings.Contains(strings.Join(mark.Blocking, " "), "not yet granted") {
		t.Errorf("blocking = %v", mark.Blocking)
	}
}

func TestMarkReportsADanglingLicenceRatherThanDroppingIt(t *testing.T) {
	r := testRegister(t)
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-1", ValidUpTo: MustParseDate("2029-01-01")})
	product := mustPutProduct(t, r, Product{SKU: "A", ISStandard: "as printed", LicenceID: licence.ID})
	r.RemoveLicence(licence.ID)

	mark := r.MarkFor(product)
	if mark.Ready {
		t.Fatal("the licence is gone; the mark cannot be ready")
	}
	if !strings.Contains(strings.Join(mark.Blocking, " "), "no longer on this register") {
		t.Errorf("blocking = %v", mark.Blocking)
	}
}

func TestMarkWithEverythingPresentStillSaysNothingAboutCorrectness(t *testing.T) {
	r := testRegister(t)
	licence := mustPutLicence(t, r, Licence{Stage: StageGranted, CMLNumber: "CM/L-0000000", ValidUpTo: MustParseDate("2029-01-01")})
	product := mustPutProduct(t, r, Product{SKU: "A", Name: "thing", ISStandard: "as printed on our licence", LicenceID: licence.ID})

	mark := r.MarkFor(product)
	if !mark.Ready {
		t.Fatalf("all three strings are present: %v", mark.Blocking)
	}
	if !strings.Contains(flat(t, mark.SVG), "says nothing about whether the marking is correct") {
		t.Error("a complete representation must still disclaim correctness, inside the drawing")
	}
	if !strings.Contains(mark.Text, "CM/L-0000000") {
		t.Errorf("the licence number must appear in the proofing block:\n%s", mark.Text)
	}
}

func TestClipToDoesNotCutARuneInHalf(t *testing.T) {
	// A product name in Devanagari must not become invalid UTF-8 in the block
	// the holder proofreads their strings in.
	name := strings.Repeat("पेंच", 20)
	got := clipTo(name, 29)
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("expected an ellipsis, got %q", got)
	}
	for _, r := range got {
		if r == '\uFFFD' {
			t.Fatalf("clipTo produced an invalid rune: %q", got)
		}
	}
	if len([]rune(got)) != 29 {
		t.Fatalf("clipTo returned %d runes, want 29", len([]rune(got)))
	}
	if got := clipTo("short", 29); got != "short" {
		t.Fatalf("a short value must be returned as it is, got %q", got)
	}
}

func TestWrapTo(t *testing.T) {
	lines := wrapTo("one two three four five", 9)
	for _, line := range lines {
		if len(line) > 9 {
			t.Fatalf("line %q is longer than the width", line)
		}
	}
	if strings.Join(lines, " ") != "one two three four five" {
		t.Fatalf("wrapping lost or added words: %v", lines)
	}
	if got := wrapTo("   ", 10); len(got) != 1 || got[0] != "" {
		t.Fatalf("empty input = %v", got)
	}
}
