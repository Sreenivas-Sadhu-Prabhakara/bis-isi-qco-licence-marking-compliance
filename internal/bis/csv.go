package bis

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// The two files this tool writes out.
//
// Neither is a prescribed form. There is no statutory return here: a BIS licence
// holder files on BIS's own portal, and nothing in this tool is submitted
// anywhere. The schedule below is THIS TOOL'S OWN layout for the holder's own
// planning, and it says so in its first row.
//
// The template is the answer to "what shape does my data need to be in?". It
// ships with the column headings and a line describing what each column is for,
// and with NO EXAMPLE VALUES AT ALL — no specimen standard number, no specimen
// order, no specimen interval. A sample row in a compliance tool is a
// fabrication vector: the numbers in it get copied into real registers.

// WriteScheduleCSV writes every deadline on the register, graded as of a day,
// with its provenance and its draft state beside it.
func WriteScheduleCSV(w io.Writer, r *Register, asOf Date) error {
	summary := r.Summarise(asOf)
	out := csv.NewWriter(w)

	banner := "THIS TOOL'S OWN WORKING SCHEDULE — not a prescribed form, not a BIS return, submitted nowhere."
	if summary.Draft {
		banner = "DRAFT. " + banner + " At least one date below was computed from a figure that has not been confirmed."
	}
	if err := out.Write([]string{banner}); err != nil {
		return err
	}
	if err := out.Write([]string{fmt.Sprintf("Graded as of %s. Rows marked notRecorded are records this tool does not have; they are NOT in date.", asOf)}); err != nil {
		return err
	}
	if err := out.Write([]string{
		"subject", "subjectKind", "deadline", "dueDate", "weekday", "status",
		"timing", "daysFromAsOf", "computedFrom", "parameter", "parameterConfirmed",
		"draft", "missing", "notes",
	}); err != nil {
		return err
	}

	for _, d := range summary.Alerts {
		weekday := ""
		days := ""
		if !d.Due.Zero() {
			weekday = d.Due.Weekday().String()
			days = strconv.Itoa(d.Days)
		}
		notes := ""
		for i, n := range d.Notes {
			if i > 0 {
				notes += " "
			}
			notes += n
		}
		if d.Weekend != "" {
			if notes != "" {
				notes += " "
			}
			notes += d.Weekend
		}
		if err := out.Write([]string{
			d.Subject,
			d.SubjectKind,
			d.What,
			d.Due.String(),
			weekday,
			string(d.Level),
			d.Timing,
			days,
			d.From,
			string(d.Param),
			strconv.FormatBool(d.Confirmed),
			strconv.FormatBool(d.Draft),
			d.Missing,
			notes,
		}); err != nil {
			return err
		}
	}

	// The gaps go in the same file, because a schedule that lists only the dates
	// it knows about is exactly the document that lets an owner believe the
	// unknowns are fine.
	if len(summary.Gaps) > 0 {
		if err := out.Write([]string{}); err != nil {
			return err
		}
		if err := out.Write([]string{"What this tool does NOT know about your register"}); err != nil {
			return err
		}
		if err := out.Write([]string{"subject", "subjectKind", "gap", "says"}); err != nil {
			return err
		}
		for _, g := range summary.Gaps {
			if err := out.Write([]string{g.Subject, g.SubjectKind, g.What, g.Says}); err != nil {
				return err
			}
		}
	}

	out.Flush()
	return out.Error()
}

// WriteProductTemplateCSV writes the required shape of a product row: the
// headings, and one row saying what each column is for.
//
// There are deliberately no example values. A specimen "IS 1234 : 2021" or a
// specimen six-month interval in a file like this gets copied into a real
// register and then certified against, which is the harm this tool exists to
// avoid. The description row is written so that it is obviously a description —
// it begins with "DESCRIPTION ROW" — and the file says to delete it.
func WriteProductTemplateCSV(w io.Writer) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{"THIS IS A BLANK TEMPLATE. It contains no example values on purpose: a specimen standard number or interval in a compliance file gets copied into a real register. Delete the DESCRIPTION ROW and fill in your own."}); err != nil {
		return err
	}
	columns := []struct {
		head string
		what string
	}{
		{"sku", "DESCRIPTION ROW — your own code for the product. SKU or name is required."},
		{"name", "Your own name for the product, as you would recognise it on the shop floor."},
		{"isStandard", "The Indian Standard number for this product, exactly as BIS or your licence states it. This tool holds no list of standards and cannot work this out for you. Leave it blank until you have it in writing."},
		{"qco", "The Quality Control Order you have been told covers these goods, by its real title or number. Leave it blank until you have it in writing."},
		{"qcoSource", "Who told you that order applies: a BIS branch office, the ministry notification, your own reading. Write it down."},
		{"cmlNumber", "The CM/L number of the licence on this register that covers this product. Leave blank if you hold none — this tool will report it as no licence captured."},
		{"sampleDrawnOn", "YYYY-MM-DD. The most recent factory sample drawn for testing. Leave blank if none has been — this tool reports that as not recorded, not as up to date."},
		{"sampleIntervalMonths", "Whole months between factory samples under YOUR scheme. Leave blank unless you have it from your licence or BIS; this tool ships no figure for it."},
		{"sampleIntervalSource", "Which document that interval came from."},
		{"sampleIntervalEffectiveFrom", "YYYY-MM-DD. From when that document applies."},
		{"notes", "Anything else you want on the row."},
	}
	heads := make([]string, len(columns))
	whats := make([]string, len(columns))
	for i, c := range columns {
		heads[i] = c.head
		whats[i] = c.what
	}
	if err := out.Write(heads); err != nil {
		return err
	}
	if err := out.Write(whats); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}
