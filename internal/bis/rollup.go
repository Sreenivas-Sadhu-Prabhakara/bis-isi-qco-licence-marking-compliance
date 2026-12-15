package bis

import (
	"fmt"
	"sort"
)

// Counts is the strip of figures above any list of deadlines.
//
// NotRecorded is a first-class bucket, not a residue. It is shown next to the
// others on every roll-up, in the same size type, because the thing an owner
// most needs to see is how much of their position this tool does not know.
type Counts struct {
	Lapsed      int `json:"lapsed"`
	Urgent      int `json:"urgent"`
	Warn        int `json:"warn"`
	Notice      int `json:"notice"`
	InDate      int `json:"inDate"`
	NotRecorded int `json:"notRecorded"`
	Total       int `json:"total"`
}

// Count tallies deadlines by level.
func Count(rows []Deadline) Counts {
	var c Counts
	for _, row := range rows {
		c.Total++
		switch row.Level {
		case LevelLapsed:
			c.Lapsed++
		case LevelUrgent:
			c.Urgent++
		case LevelWarn:
			c.Warn++
		case LevelNotice:
			c.Notice++
		case LevelInDate:
			c.InDate++
		case LevelNotRecorded:
			c.NotRecorded++
		}
	}
	return c
}

// Gap is one thing this tool does not know, named, with what to do about it.
// Gaps are the register's own blind spots and they appear on every summary.
type Gap struct {
	SubjectKind string `json:"subjectKind"`
	SubjectID   string `json:"subjectId"`
	Subject     string `json:"subject"`
	What        string `json:"what"`
	Says        string `json:"says"`
}

// ProductStatus is one product's whole position: its deadlines, what is missing
// around it, and the worst level across the lot.
type ProductStatus struct {
	ID         string `json:"id"`
	SKU        string `json:"sku"`
	Name       string `json:"name"`
	Subject    string `json:"subject"`
	ISStandard string `json:"isStandard"`
	QCO        string `json:"qco"`

	// LicenceCaptured is whether the product is linked to a licence on this
	// register. False is its own category: a product with no licence captured is
	// never shown as in date, whatever its testing looks like.
	LicenceCaptured bool   `json:"licenceCaptured"`
	LicenceID       string `json:"licenceId"`
	LicenceLabel    string `json:"licenceLabel"`
	// LicenceMissing is set when the product points at a licence that is no
	// longer on the register. A dangling link is reported loudly, because
	// quietly treating it as "no licence needed" is the failure that looks like
	// a success.
	LicenceMissing bool `json:"licenceMissing"`

	Deadlines []Deadline `json:"deadlines"`
	// LicenceDeadlines are the licence's own deadlines, repeated here so a
	// product's position can be read in one place. They stay attributed to the
	// licence.
	LicenceDeadlines []Deadline `json:"licenceDeadlines"`

	Worst  Level    `json:"worst"`
	Counts Counts   `json:"counts"`
	Gaps   []Gap    `json:"gaps"`
	Draft  bool     `json:"draft"`
	Why    []string `json:"why"`
	Says   string   `json:"says"`
}

// ProductStatusOf grades one product as of a day.
func (r *Register) ProductStatusOf(p Product, asOf Date) ProductStatus {
	out := ProductStatus{
		ID:         p.ID,
		SKU:        p.SKU,
		Name:       p.Name,
		Subject:    p.ProductLabel(),
		ISStandard: p.ISStandard,
		QCO:        p.QCO,
		LicenceID:  p.LicenceID,
		Deadlines:  r.ProductDeadlines(p, asOf),
		Gaps:       []Gap{},
		Why:        []string{},
	}

	gap := func(what, says string) {
		out.Gaps = append(out.Gaps, Gap{
			SubjectKind: "product", SubjectID: p.ID, Subject: out.Subject,
			What: what, Says: says,
		})
	}

	// The licence link.
	switch {
	case p.LicenceID == "":
		gap("no licence captured",
			fmt.Sprintf("%s is not linked to any BIS licence on this register. Until it is, nothing here says this product may carry the Standard Mark. If you hold a licence that covers it, add the licence and link it; if you do not, that is the thing to take to BIS.", out.Subject))
	default:
		licence, ok := r.FindLicence(p.LicenceID)
		if !ok {
			out.LicenceMissing = true
			gap("the linked licence is gone",
				fmt.Sprintf("%s is linked to a licence that is no longer on this register. The link has been left in place on purpose rather than cleared, because a product silently losing its licence would read as a product that never needed one.", out.Subject))
			break
		}
		out.LicenceCaptured = true
		out.LicenceLabel = licence.LicenceLabel()
		out.LicenceDeadlines = r.LicenceDeadlines(licence, asOf)
	}

	// The determination this tool cannot make.
	if p.ISStandard == "" {
		gap("no IS standard recorded",
			fmt.Sprintf("No Indian Standard number is recorded against %s. This tool cannot work out which standard applies to a product — that mapping is published regulation and getting it wrong sends you to certify against the wrong standard. Ask BIS or the ministry that notified the order, then record their answer here.", out.Subject))
	}
	if p.QCO == "" {
		gap("no Quality Control Order recorded",
			fmt.Sprintf("No Quality Control Order is recorded against %s. This tool does not hold a list of orders and will not tell you whether one covers your goods. Get that in writing and record it here with who told you.", out.Subject))
	} else if p.QCOSource == "" {
		gap("no source for the Quality Control Order",
			fmt.Sprintf("A Quality Control Order is recorded against %s but not who said it applies. Write down the source, so the next person reading this register knows whether it came from BIS or from a guess.", out.Subject))
	}

	all := append(append([]Deadline{}, out.Deadlines...), out.LicenceDeadlines...)
	out.Counts = Count(all)
	for _, d := range all {
		out.Worst = Worse(out.Worst, d.Level)
		if d.Draft {
			out.Draft = true
			out.Why = append(out.Why, d.Says)
		}
	}
	// A product with no licence captured, or one whose licence has vanished, can
	// never be "in date" however good its testing looks.
	if !out.LicenceCaptured {
		out.Worst = Worse(out.Worst, LevelNotRecorded)
	}
	if out.Worst == "" {
		out.Worst = LevelNotRecorded
	}
	out.Says = productSentence(out)
	return out
}

func productSentence(s ProductStatus) string {
	head := s.Subject + ": "
	if !s.LicenceCaptured {
		if s.LicenceMissing {
			return head + "the BIS licence this product was linked to is no longer on the register. Nothing here supports marking it."
		}
		return head + "no BIS licence is captured for this product. Nothing here supports marking it."
	}
	body := fmt.Sprintf("worst of %d tracked %s is %q", s.Counts.Total, pluralWord(s.Counts.Total, "deadline", "deadlines"), s.Worst.Label())
	if s.Counts.NotRecorded > 0 {
		body += fmt.Sprintf("; %d of them %s NOT RECORDED", s.Counts.NotRecorded, pluralWord(s.Counts.NotRecorded, "is", "are"))
	}
	if s.Draft {
		body += "; DRAFT, because at least one date comes from an unconfirmed figure"
	}
	return head + body + "."
}

// Summary is the whole register as of a day: the counts, the gaps, every
// product's position, and the one thing an owner reads first — whether this is a
// draft.
type Summary struct {
	AsOf     Date            `json:"asOf"`
	Counts   Counts          `json:"counts"`
	Products []ProductStatus `json:"products"`
	Alerts   []Deadline      `json:"alerts"`
	Gaps     []Gap           `json:"gaps"`

	Licences int `json:"licences"`
	// ProductsNoLicence, ProductsNoStandard and ProductsNoTestReport are the
	// three "not recorded" headcounts that must never be rolled into a total
	// that reads as compliant.
	ProductsTotal        int `json:"productsTotal"`
	ProductsNoLicence    int `json:"productsNoLicence"`
	ProductsNoStandard   int `json:"productsNoStandard"`
	ProductsNoTestReport int `json:"productsNoTestReport"`
	LicencesAppliedFor   int `json:"licencesAppliedFor"`

	// Draft is the structural block. It is true whenever any deadline on the
	// register was derived from a parameter the operator has not confirmed, and
	// nothing in the interface or the export can clear it except confirming the
	// figures.
	Draft        bool     `json:"draft"`
	DraftReasons []string `json:"draftReasons"`
	Headline     string   `json:"headline"`
	Note         string   `json:"note"`
}

// Summarise grades the whole register as of a day.
func (r *Register) Summarise(asOf Date) Summary {
	out := Summary{
		AsOf:         asOf,
		Products:     []ProductStatus{},
		Alerts:       r.Alerts(asOf),
		Gaps:         []Gap{},
		Licences:     len(r.Licences),
		DraftReasons: []string{},
	}
	out.Counts = Count(out.Alerts)

	for _, l := range r.Licences {
		if l.Stage == StageAppliedFor {
			out.LicencesAppliedFor++
		}
		if l.CMLNumber == "" && l.Stage == StageGranted {
			out.Gaps = append(out.Gaps, Gap{
				SubjectKind: "licence", SubjectID: l.ID, Subject: l.LicenceLabel(),
				What: "no licence number recorded",
				Says: "This licence is recorded as granted but carries no CM/L number. The number is what goes on the goods, so a licence without one cannot support a mark.",
			})
		}
	}

	for _, p := range r.Products {
		status := r.ProductStatusOf(p, asOf)
		out.Products = append(out.Products, status)
		out.ProductsTotal++
		if !status.LicenceCaptured {
			out.ProductsNoLicence++
		}
		if p.ISStandard == "" {
			out.ProductsNoStandard++
		}
		if _, ok := p.NewestConformingReport(); !ok {
			out.ProductsNoTestReport++
		}
		out.Gaps = append(out.Gaps, status.Gaps...)
	}

	sort.SliceStable(out.Products, func(i, j int) bool {
		a, b := out.Products[i], out.Products[j]
		if a.Worst.Rank() != b.Worst.Rank() {
			return a.Worst.Rank() < b.Worst.Rank()
		}
		return a.Subject < b.Subject
	})

	// The DRAFT stamp. Two things set it: an unconfirmed parameter behind any
	// date on the board, and an unconfirmed parameter sitting in the settings at
	// all, because the interface offers to compute from it.
	seen := map[ParamKey]bool{}
	for _, d := range out.Alerts {
		if d.Draft && d.Param != "" && !seen[d.Param] {
			seen[d.Param] = true
			out.Draft = true
			out.DraftReasons = append(out.DraftReasons,
				fmt.Sprintf("%s — %s", d.What, r.Params.Get(d.Param).Why()))
		}
	}
	for _, p := range r.Products {
		if p.SampleInterval.Set() && !p.SampleInterval.Usable() {
			out.Draft = true
			out.DraftReasons = append(out.DraftReasons,
				fmt.Sprintf("%s — the sample-testing interval set on this product is not confirmed with a source and an effective date", p.ProductLabel()))
		}
	}

	out.Headline = summaryHeadline(out)
	out.Note = "This tool tracks the licences and reports you have entered. It does not determine which Indian Standard or Quality Control Order applies to your goods, it is connected to no BIS system, and it makes nobody compliant. A product you have not entered cannot appear here, and a date typed wrongly stays wrong."
	return out
}

func summaryHeadline(s Summary) string {
	if s.ProductsTotal == 0 && s.Licences == 0 {
		return "Nothing on the register yet. Add the BIS licences you hold or have applied for, then the products they cover, then the dates off your own documents."
	}
	parts := fmt.Sprintf("On %s: %d %s and %d %s on the register.",
		s.AsOf, s.Licences, pluralWord(s.Licences, "licence", "licences"), s.ProductsTotal, pluralWord(s.ProductsTotal, "product", "products"))

	bad := s.Counts.Lapsed + s.Counts.Urgent
	switch {
	case bad > 0:
		parts += fmt.Sprintf(" %d %s lapsed or due now.", bad, pluralWord(bad, "deadline is", "deadlines are"))
	case s.Counts.Total > 0:
		parts += " Nothing is lapsed or due inside the final reminder."
	}

	// The unknowns are never left to be inferred from the absence of a warning.
	if s.Counts.NotRecorded > 0 {
		parts += fmt.Sprintf(" %d %s NOT RECORDED — this tool does not know where %s stand, and that is not the same as them being in order.",
			s.Counts.NotRecorded, pluralWord(s.Counts.NotRecorded, "deadline is", "deadlines are"), pluralWord(s.Counts.NotRecorded, "it", "they"))
	}
	if s.ProductsNoLicence > 0 {
		parts += fmt.Sprintf(" %d %s no BIS licence captured.", s.ProductsNoLicence, pluralWord(s.ProductsNoLicence, "product has", "products have"))
	}
	if s.ProductsNoTestReport > 0 {
		parts += fmt.Sprintf(" %d %s no conforming laboratory report on the register.", s.ProductsNoTestReport, pluralWord(s.ProductsNoTestReport, "product has", "products have"))
	}
	if s.Draft {
		parts += " DRAFT: at least one date on this summary was computed from a figure you have not confirmed."
	}
	return parts
}
