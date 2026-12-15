package bis

import (
	"fmt"
	"strings"
)

// THIS FILE IS THE ONLY PLACE A MARK LAYOUT IS CONSTRUCTED IN THIS TOOL.
//
// It does not reproduce the prescribed ISI mark and it does not claim to.
//
// The Standard Mark is a PRESCRIBED marking. Its proportions, its border, its
// typography, the position of the standard number and of the licence number,
// and how it is reproduced on goods and on packaging are set out by the Bureau
// of Indian Standards — in the Bureau of Indian Standards (Conformity
// Assessment) Regulations, 2018 and in the directions BIS issues under them.
// We could not source that construction, so we do not draw it, and nothing in
// this tool should be cut into a die, printed on a label, or sent to a printer.
//
// Goods marked wrongly are liable to seizure, and the holder to penalty, under
// the Bureau of Indian Standards Act, 2016. An authoritative-looking wrong
// layout is therefore worse than no layout at all. What this file produces is a
// PROOFING AID: it puts the standard number, the licence number and the product
// side by side so the holder can check that the three strings that have to
// appear on the goods are the right ones, and it says in the output itself —
// not only in a tooltip, not only in the README — that it is this tool's own
// working representation and not the prescribed mark.
//
// The disclaimer is rendered INSIDE the drawing, not beside it, so that it
// cannot be separated from the drawing by copying, screenshotting or saving it.
//
// If you later source the prescribed construction, change this file and nothing
// else.

// MarkDisclaimer is the single sentence that travels with every representation
// this file produces, in the interface, in the text block and inside the SVG.
const MarkDisclaimer = "THIS TOOL'S OWN WORKING REPRESENTATION — NOT THE PRESCRIBED STANDARD MARK. Check the construction against the Bureau of Indian Standards' current specification before it reaches a label, a product or a die."

// MarkField is one string that has to appear with the mark, with where this
// tool got it from and whether it is there at all.
type MarkField struct {
	Label string `json:"label"`
	Value string `json:"value"`
	From  string `json:"from"`
	// Missing is true when the holder has not recorded the value. A mark
	// representation with a missing field is rendered with the gap visible and
	// is never presented as ready for anything.
	Missing bool   `json:"missing"`
	Why     string `json:"why"`
}

// MarkRepresentation is the proofing aid for one product.
type MarkRepresentation struct {
	ProductID string      `json:"productId"`
	Subject   string      `json:"subject"`
	Fields    []MarkField `json:"fields"`
	// Ready is false whenever any required string is missing. It means "the
	// three strings are all present", and nothing more: it is NOT a statement
	// that the marking is correct or that the product may be marked.
	Ready bool `json:"ready"`
	// Blocking lists what stops even this proofing aid from being filled in.
	Blocking []string `json:"blocking"`
	// Text is the fields as a plain block, disclaimer first.
	Text string `json:"text"`
	// SVG is a schematic with the disclaimer rendered inside it.
	SVG string `json:"svg"`
	// Disclaimer is repeated here so a caller that renders only part of this
	// struct still has it to hand.
	Disclaimer string `json:"disclaimer"`
}

// MarkFor builds the proofing aid for one product.
func (r *Register) MarkFor(p Product) MarkRepresentation {
	out := MarkRepresentation{
		ProductID:  p.ID,
		Subject:    p.ProductLabel(),
		Blocking:   []string{},
		Disclaimer: MarkDisclaimer,
	}

	standard := MarkField{
		Label: "Indian Standard number",
		Value: p.ISStandard,
		From:  "entered by you against this product",
	}
	if standard.Value == "" {
		standard.Missing = true
		standard.Why = "No Indian Standard number is recorded. This tool cannot work out which standard applies to a product — ask BIS or the ministry that notified the order."
	}

	licenceNumber := MarkField{
		Label: "BIS licence number (CM/L)",
		From:  "the licence this product is linked to on this register",
	}
	switch {
	case p.LicenceID == "":
		licenceNumber.Missing = true
		licenceNumber.Why = "This product is not linked to a licence on this register."
	default:
		licence, ok := r.FindLicence(p.LicenceID)
		switch {
		case !ok:
			licenceNumber.Missing = true
			licenceNumber.Why = "The licence this product was linked to is no longer on this register."
		case licence.Stage == StageAppliedFor:
			licenceNumber.Missing = true
			licenceNumber.Why = "The licence is recorded as applied for and not yet granted. No Standard Mark may be applied under an application."
		case licence.CMLNumber == "":
			licenceNumber.Missing = true
			licenceNumber.Why = "The linked licence carries no CM/L number on this register."
		default:
			licenceNumber.Value = licence.CMLNumber
		}
	}

	product := MarkField{
		Label: "Product",
		Value: p.ProductLabel(),
		From:  "entered by you against this product",
	}

	out.Fields = []MarkField{standard, licenceNumber, product}
	out.Ready = true
	for _, f := range out.Fields {
		if f.Missing {
			out.Ready = false
			out.Blocking = append(out.Blocking, f.Label+": "+f.Why)
		}
	}

	out.Text = markText(out)
	out.SVG = markSVG(out)
	return out
}

func markText(m MarkRepresentation) string {
	var b strings.Builder
	b.WriteString("+----------------------------------------------------------+\n")
	for _, line := range wrapTo(MarkDisclaimer, 56) {
		fmt.Fprintf(&b, "| %-56s |\n", line)
	}
	b.WriteString("+----------------------------------------------------------+\n")
	for _, f := range m.Fields {
		value := f.Value
		if f.Missing {
			value = "<<< not recorded >>>"
		}
		fmt.Fprintf(&b, "| %-26s %-29s |\n", f.Label, clipTo(value, 29))
	}
	b.WriteString("+----------------------------------------------------------+\n")
	if !m.Ready {
		b.WriteString("| INCOMPLETE — see the blocking list.                       |\n")
		b.WriteString("+----------------------------------------------------------+\n")
	}
	return b.String()
}

// markSVG draws a schematic box with the three strings and the disclaimer
// inside it. It is deliberately plain: no ISI monogram, no border proportions,
// nothing that could be mistaken for the prescribed construction.
func markSVG(m MarkRepresentation) string {
	lines := wrapTo(MarkDisclaimer, 60)
	height := 108 + 20*len(lines) + 24*len(m.Fields)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 440 %d" role="img" aria-label="Working representation of the mark strings, not the prescribed Standard Mark">`, height)
	b.WriteString(`<title>Working representation — not the prescribed Standard Mark</title>`)
	fmt.Fprintf(&b, `<desc>%s</desc>`, escapeXML(MarkDisclaimer))
	fmt.Fprintf(&b, `<rect x="1" y="1" width="438" height="%d" fill="none" stroke="currentColor" stroke-width="2" stroke-dasharray="7 5"/>`, height-2)

	y := 26
	for _, line := range lines {
		fmt.Fprintf(&b, `<text x="18" y="%d" font-family="monospace" font-size="11" font-weight="bold" fill="currentColor">%s</text>`, y, escapeXML(line))
		y += 20
	}
	y += 10
	fmt.Fprintf(&b, `<line x1="18" y1="%d" x2="422" y2="%d" stroke="currentColor" stroke-width="1"/>`, y, y)
	y += 26

	for _, f := range m.Fields {
		value := f.Value
		if f.Missing {
			value = "not recorded"
		}
		fmt.Fprintf(&b, `<text x="18" y="%d" font-family="monospace" font-size="10" fill="currentColor" opacity="0.7">%s</text>`, y, escapeXML(f.Label))
		fmt.Fprintf(&b, `<text x="210" y="%d" font-family="monospace" font-size="13" fill="currentColor">%s</text>`, y, escapeXML(value))
		y += 24
	}

	y += 12
	status := "All three strings are present. That says nothing about whether the marking is correct."
	if !m.Ready {
		status = "INCOMPLETE — at least one string is not recorded."
	}
	for _, line := range wrapTo(status, 64) {
		fmt.Fprintf(&b, `<text x="18" y="%d" font-family="monospace" font-size="9" fill="currentColor" opacity="0.75">%s</text>`, y, escapeXML(line))
		y += 14
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func escapeXML(s string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return replacer.Replace(s)
}

// wrapTo breaks text onto lines of at most width characters, on word
// boundaries, so the disclaimer fits whatever it is drawn into.
func wrapTo(s string, width int) []string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return []string{""}
	}
	out := []string{}
	line := words[0]
	for _, word := range words[1:] {
		if len(line)+1+len(word) > width {
			out = append(out, line)
			line = word
			continue
		}
		line += " " + word
	}
	return append(out, line)
}

// clipTo shortens a value to fit the text block. It counts runes, not bytes: a
// product name in Devanagari or Tamil cut mid-rune would put invalid UTF-8 into
// the output, and this block is the one place a holder proofreads their strings.
func clipTo(s string, width int) string {
	runes := []rune(s)
	if len(runes) <= width {
		return s
	}
	if width <= 1 {
		return string(runes[:width])
	}
	return string(runes[:width-1]) + "…"
}
