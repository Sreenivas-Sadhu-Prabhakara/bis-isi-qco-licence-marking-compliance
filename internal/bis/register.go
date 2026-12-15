package bis

import (
	"fmt"
	"sort"
	"strings"
)

// Caps. A factory holds a handful of licences and a few dozen covered products,
// not thousands; these exist so a broken import cannot fill the disk.
const (
	MaxTextLen    = 500
	MaxLicences   = 500
	MaxProducts   = 5000
	MaxReports    = 200
	earliestYear  = 1900
	latestYear    = 2200
	MaxIDTextLen  = 80
	MaxOutcomeLen = 40
)

// Stage is where a licence has got to. An application that has been filed is
// NOT a licence: goods may not carry the Standard Mark on the strength of one,
// and this tool never grades a pending application as though it were granted.
type Stage string

const (
	StageAppliedFor Stage = "appliedFor"
	StageGranted    Stage = "granted"
)

// ParseStage validates a stage arriving from a form or a data file, rather than
// trusting whatever the select element sent.
func ParseStage(raw string) (Stage, error) {
	switch Stage(strings.TrimSpace(raw)) {
	case StageAppliedFor:
		return StageAppliedFor, nil
	case StageGranted, "":
		return StageGranted, nil
	default:
		return "", fmt.Errorf("%q is not a licence stage: use %q or %q", raw, StageAppliedFor, StageGranted)
	}
}

// Label is the operator-facing wording for a stage.
func (s Stage) Label() string {
	switch s {
	case StageAppliedFor:
		return "applied for, not yet granted"
	default:
		return "granted"
	}
}

// Licence is one BIS licence the holder already has, or has applied for.
//
// The licence number and the factory address are commercially sensitive. They
// are held in the local data file, written owner-only, and sent nowhere: this
// tool makes no outbound network call of any kind.
type Licence struct {
	ID    string `json:"id"`
	Stage Stage  `json:"stage"`

	// CMLNumber is the BIS licence number as printed — the CM/L form. Blank
	// while an application is pending, which is correct and expected.
	CMLNumber string `json:"cmlNumber"`
	// Scheme is the certification scheme the licence names, copied from the
	// licence itself. This tool ships no list of schemes and asserts nothing
	// about which one covers which goods.
	Scheme  string `json:"scheme"`
	Holder  string `json:"holder"`
	Factory string `json:"factory"`

	AppliedOn Date `json:"appliedOn"`
	GrantedOn Date `json:"grantedOn"`
	// ValidUpTo is the last day of validity as PRINTED ON THE LICENCE. This is
	// the only validity figure this tool trusts without a DRAFT stamp, because
	// it came off the document rather than out of an arithmetic parameter.
	ValidUpTo Date `json:"validUpTo"`

	// A renewal that has been applied for and not granted does not extend
	// anything. Both dates are kept so the holder can see where the application
	// is, and neither improves the licence's status until ValidUpTo itself is
	// updated from the renewed licence.
	RenewalAppliedOn Date `json:"renewalAppliedOn"`
	RenewalGrantedOn Date `json:"renewalGrantedOn"`

	// MarkingFeeNextDueOn is the next marking-fee date as the licence or the
	// branch office states it. MarkingFeeLastPaidOn is what the holder last
	// paid, used to project the next one when no stated date is available.
	MarkingFeeNextDueOn  Date `json:"markingFeeNextDueOn"`
	MarkingFeeLastPaidOn Date `json:"markingFeeLastPaidOn"`

	Notes string `json:"notes"`
}

// Outcome is what a laboratory report says. The empty value is NOT RECORDED and
// is reported as its own state; it is never read as a pass.
type Outcome string

const (
	OutcomeNotRecorded    Outcome = ""
	OutcomeConforms       Outcome = "conforms"
	OutcomeDoesNotConform Outcome = "doesNotConform"
	OutcomeAwaited        Outcome = "awaited"
)

// ParseOutcome validates an outcome arriving from a form. An unknown value is
// refused rather than stored, because a select element submits its own label
// text when an option has no explicit value and a mislabelled outcome here
// would be read as a pass.
func ParseOutcome(raw string) (Outcome, error) {
	switch Outcome(strings.TrimSpace(raw)) {
	case OutcomeNotRecorded:
		return OutcomeNotRecorded, nil
	case OutcomeConforms:
		return OutcomeConforms, nil
	case OutcomeDoesNotConform:
		return OutcomeDoesNotConform, nil
	case OutcomeAwaited:
		return OutcomeAwaited, nil
	default:
		return "", fmt.Errorf("%q is not a test outcome this tool records: use conforms, doesNotConform, awaited, or leave it blank for not recorded", raw)
	}
}

// Label is the operator-facing wording for an outcome.
func (o Outcome) Label() string {
	switch o {
	case OutcomeConforms:
		return "conforms"
	case OutcomeDoesNotConform:
		return "does not conform"
	case OutcomeAwaited:
		return "result awaited"
	default:
		return "not recorded"
	}
}

// TestReport is one laboratory report held against a product.
type TestReport struct {
	ReportNumber string `json:"reportNumber"`
	Lab          string `json:"lab"`
	// SampleDrawnOn is when the sample this report covers was drawn at the
	// factory, which is what the next test interval runs from.
	SampleDrawnOn Date `json:"sampleDrawnOn"`
	IssuedOn      Date `json:"issuedOn"`
	// ValidUpTo is the validity the report itself carries, if it carries one.
	// Zero means the report states none — reported as such, never guessed.
	ValidUpTo Date    `json:"validUpTo"`
	Outcome   Outcome `json:"outcome"`
	Notes     string  `json:"notes"`
}

// Product is one SKU the factory makes and marks.
//
// The IS standard and the Quality Control Order are OPERATOR-ENTERED and ship
// empty. This tool holds no product-to-standard mapping and no list of Quality
// Control Orders, and it will not tell anybody which standard applies to what
// they make: that mapping is published regulation running to hundreds of orders,
// and a wrong answer sends a manufacturer to certify against the wrong standard.
// Ask BIS or the administrative ministry for the determination, then record it
// here so the deadlines can be tracked against it.
type Product struct {
	ID   string `json:"id"`
	SKU  string `json:"sku"`
	Name string `json:"name"`

	// ISStandard is the standard number exactly as the holder was told it, e.g.
	// as printed on their own licence. Nothing is seeded and nothing is checked
	// against a list, because this tool has no list.
	ISStandard string `json:"isStandard"`
	// QCO is the Quality Control Order the holder was told covers these goods,
	// and QCOSource is who told them — the branch office, the ministry
	// notification, their own reading. Both ship empty.
	QCO       string `json:"qco"`
	QCOSource string `json:"qcoSource"`

	// LicenceID links the product to a licence on this register. Empty means NO
	// LICENCE CAPTURED, which is its own category in every roll-up and never
	// reads as compliant.
	LicenceID string `json:"licenceId"`

	// SampleDrawnOn is the most recent factory sample drawn, where it is not yet
	// covered by a report below.
	SampleDrawnOn Date `json:"sampleDrawnOn"`

	// SampleInterval optionally overrides the register-wide sample-testing
	// interval for this product, carrying its own source note, effective date
	// and confirmation exactly like the register-wide one.
	SampleInterval Param `json:"sampleInterval"`

	Reports []TestReport `json:"reports"`
	Notes   string       `json:"notes"`
}

// Holder is who the register belongs to. Shown only back to the operator.
type Holder struct {
	Firm    string `json:"firm"`
	Factory string `json:"factory"`
	Contact string `json:"contact"`
	Note    string `json:"note"`
}

// Register is the whole data file.
type Register struct {
	Holder   Holder    `json:"holder"`
	Tiers    Tiers     `json:"tiers"`
	Params   Params    `json:"params"`
	Licences []Licence `json:"licences"`
	Products []Product `json:"products"`
	NextID   int       `json:"nextId"`
}

// New starts an empty register: default reminder tiers, and every scheme
// parameter present but empty and unconfirmed.
func New() *Register {
	return &Register{
		Tiers:    DefaultTiers(),
		Params:   NewParams(),
		Licences: []Licence{},
		Products: []Product{},
		NextID:   1,
	}
}

// Normalise tidies a register loaded from disk: it repairs the tiers and
// parameters, clips every text field, drops a row with no identity, and sorts.
// A data file edited by hand is still a data file and the tool has to cope.
func (r *Register) Normalise() {
	r.Tiers = r.Tiers.Normalise()
	if r.Params == nil {
		r.Params = NewParams()
	}
	r.Params.Normalise()

	r.Holder.Firm = clip(r.Holder.Firm)
	r.Holder.Factory = clip(r.Holder.Factory)
	r.Holder.Contact = clip(r.Holder.Contact)
	r.Holder.Note = clip(r.Holder.Note)

	licences := make([]Licence, 0, len(r.Licences))
	seen := map[string]bool{}
	for _, l := range r.Licences {
		l.canonicalise()
		if l.ID == "" || seen[l.ID] {
			continue
		}
		seen[l.ID] = true
		licences = append(licences, l)
		if len(licences) >= MaxLicences {
			break
		}
	}
	r.Licences = licences

	products := make([]Product, 0, len(r.Products))
	seenP := map[string]bool{}
	for _, p := range r.Products {
		p.canonicalise()
		if p.ID == "" || seenP[p.ID] {
			continue
		}
		seenP[p.ID] = true
		products = append(products, p)
		if len(products) >= MaxProducts {
			break
		}
	}
	r.Products = products

	if r.NextID < 1 {
		r.NextID = 1
	}
	r.sort()
}

func (r *Register) sort() {
	sort.SliceStable(r.Licences, func(i, j int) bool {
		a, b := r.Licences[i], r.Licences[j]
		if a.CMLNumber != b.CMLNumber {
			return a.CMLNumber < b.CMLNumber
		}
		return a.ID < b.ID
	})
	sort.SliceStable(r.Products, func(i, j int) bool {
		a, b := r.Products[i], r.Products[j]
		if a.SKU != b.SKU {
			return a.SKU < b.SKU
		}
		return a.ID < b.ID
	})
}

func (l *Licence) canonicalise() {
	l.ID = clipID(l.ID)
	l.CMLNumber = clip(l.CMLNumber)
	l.Scheme = clip(l.Scheme)
	l.Holder = clip(l.Holder)
	l.Factory = clip(l.Factory)
	l.Notes = clip(l.Notes)
	if stage, err := ParseStage(string(l.Stage)); err == nil {
		l.Stage = stage
	} else {
		l.Stage = StageGranted
	}
}

func (p *Product) canonicalise() {
	p.ID = clipID(p.ID)
	p.SKU = clip(p.SKU)
	p.Name = clip(p.Name)
	p.ISStandard = clip(p.ISStandard)
	p.QCO = clip(p.QCO)
	p.QCOSource = clip(p.QCOSource)
	p.LicenceID = clipID(p.LicenceID)
	p.Notes = clip(p.Notes)

	p.SampleInterval.Key = ParamSampleTestMonths
	p.SampleInterval.Source = clip(p.SampleInterval.Source)
	if p.SampleInterval.Months < 0 {
		p.SampleInterval.Months = 0
	}
	if p.SampleInterval.Months > MaxParamMonths {
		p.SampleInterval.Months = MaxParamMonths
	}
	if !p.SampleInterval.Set() {
		p.SampleInterval.Confirmed = false
	}

	reports := make([]TestReport, 0, len(p.Reports))
	for _, rep := range p.Reports {
		rep.ReportNumber = clip(rep.ReportNumber)
		rep.Lab = clip(rep.Lab)
		rep.Notes = clip(rep.Notes)
		if outcome, err := ParseOutcome(string(rep.Outcome)); err == nil {
			rep.Outcome = outcome
		} else {
			// An outcome the tool does not recognise becomes NOT RECORDED, never
			// a pass. Losing the word is better than reading it as "conforms".
			rep.Outcome = OutcomeNotRecorded
		}
		reports = append(reports, rep)
		if len(reports) >= MaxReports {
			break
		}
	}
	// Newest report first, by the day the sample was drawn, then by issue date.
	sort.SliceStable(reports, func(i, j int) bool {
		a, b := reports[i], reports[j]
		if !a.SampleDrawnOn.Equal(b.SampleDrawnOn) {
			return b.SampleDrawnOn.Before(a.SampleDrawnOn)
		}
		return b.IssuedOn.Before(a.IssuedOn)
	})
	p.Reports = reports
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > MaxTextLen {
		s = strings.TrimSpace(s[:MaxTextLen])
	}
	return s
}

func clipID(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > MaxIDTextLen {
		s = s[:MaxIDTextLen]
	}
	return s
}

// ---------- lookups ----------

// FindLicence returns a licence by id.
func (r *Register) FindLicence(id string) (Licence, bool) {
	for _, l := range r.Licences {
		if l.ID == id {
			return l, true
		}
	}
	return Licence{}, false
}

// FindProduct returns a product by id.
func (r *Register) FindProduct(id string) (Product, bool) {
	for _, p := range r.Products {
		if p.ID == id {
			return p, true
		}
	}
	return Product{}, false
}

// LicenceLabel is how a licence is named in an alert. It falls back to the
// scheme or the internal id so that a licence with no number — which is the
// normal state of a pending application — is still nameable.
func (l Licence) LicenceLabel() string {
	switch {
	case l.CMLNumber != "":
		return l.CMLNumber
	case l.Scheme != "":
		return "licence (" + l.Scheme + ", no number recorded)"
	default:
		return "licence " + l.ID + " (no number recorded)"
	}
}

// ProductLabel is how a product is named in an alert.
func (p Product) ProductLabel() string {
	switch {
	case p.SKU != "" && p.Name != "":
		return p.SKU + " — " + p.Name
	case p.SKU != "":
		return p.SKU
	case p.Name != "":
		return p.Name
	default:
		return "product " + p.ID
	}
}

// ---------- writes ----------

func (r *Register) nextID(prefix string) string {
	if r.NextID < 1 {
		r.NextID = 1
	}
	id := fmt.Sprintf("%s-%d", prefix, r.NextID)
	r.NextID++
	return id
}

// PutLicence adds or replaces a licence. An empty id means a new row.
func (r *Register) PutLicence(in Licence) (Licence, error) {
	in.canonicalise()
	if err := in.validate(); err != nil {
		return Licence{}, err
	}
	if in.ID == "" {
		if len(r.Licences) >= MaxLicences {
			return Licence{}, fmt.Errorf("this register already holds %d licences", MaxLicences)
		}
		in.ID = r.nextID("lic")
		r.Licences = append(r.Licences, in)
		r.sort()
		return in, nil
	}
	for i := range r.Licences {
		if r.Licences[i].ID == in.ID {
			r.Licences[i] = in
			r.sort()
			return in, nil
		}
	}
	return Licence{}, fmt.Errorf("no licence with that reference is on the register")
}

// RemoveLicence deletes a licence. Products that pointed at it are left
// pointing at it on purpose: the dangling link is reported loudly as a product
// whose licence is missing, rather than silently cleared, which would turn a
// deletion into a product that looks like it never needed a licence.
func (r *Register) RemoveLicence(id string) bool {
	for i := range r.Licences {
		if r.Licences[i].ID == id {
			r.Licences = append(r.Licences[:i], r.Licences[i+1:]...)
			return true
		}
	}
	return false
}

// PutProduct adds or replaces a product. An empty id means a new row.
func (r *Register) PutProduct(in Product) (Product, error) {
	in.canonicalise()
	if err := in.validate(); err != nil {
		return Product{}, err
	}
	if in.LicenceID != "" {
		if _, ok := r.FindLicence(in.LicenceID); !ok {
			return Product{}, fmt.Errorf("no licence with that reference is on the register")
		}
	}
	if in.ID == "" {
		if len(r.Products) >= MaxProducts {
			return Product{}, fmt.Errorf("this register already holds %d products", MaxProducts)
		}
		in.ID = r.nextID("sku")
		r.Products = append(r.Products, in)
		r.sort()
		return in, nil
	}
	for i := range r.Products {
		if r.Products[i].ID == in.ID {
			// Reports are managed through their own endpoint so that editing a
			// product's details cannot silently drop its laboratory history.
			in.Reports = r.Products[i].Reports
			r.Products[i] = in
			r.sort()
			return in, nil
		}
	}
	return Product{}, fmt.Errorf("no product with that reference is on the register")
}

// RemoveProduct deletes a product and its reports.
func (r *Register) RemoveProduct(id string) bool {
	for i := range r.Products {
		if r.Products[i].ID == id {
			r.Products = append(r.Products[:i], r.Products[i+1:]...)
			return true
		}
	}
	return false
}

// AddReport files a laboratory report against a product.
func (r *Register) AddReport(productID string, in TestReport) (Product, error) {
	in.ReportNumber = clip(in.ReportNumber)
	in.Lab = clip(in.Lab)
	in.Notes = clip(in.Notes)
	outcome, err := ParseOutcome(string(in.Outcome))
	if err != nil {
		return Product{}, err
	}
	in.Outcome = outcome
	if err := in.validate(); err != nil {
		return Product{}, err
	}
	for i := range r.Products {
		if r.Products[i].ID != productID {
			continue
		}
		if len(r.Products[i].Reports) >= MaxReports {
			return Product{}, fmt.Errorf("this product already holds %d reports", MaxReports)
		}
		r.Products[i].Reports = append(r.Products[i].Reports, in)
		r.Products[i].canonicalise()
		return r.Products[i], nil
	}
	return Product{}, fmt.Errorf("no product with that reference is on the register")
}

// RemoveReport deletes one report from a product, found by its position in the
// stored (newest first) order.
func (r *Register) RemoveReport(productID string, index int) (Product, error) {
	for i := range r.Products {
		if r.Products[i].ID != productID {
			continue
		}
		reports := r.Products[i].Reports
		if index < 0 || index >= len(reports) {
			return Product{}, fmt.Errorf("there is no report at position %d against this product", index)
		}
		r.Products[i].Reports = append(reports[:index], reports[index+1:]...)
		return r.Products[i], nil
	}
	return Product{}, fmt.Errorf("no product with that reference is on the register")
}

// SetParam stores one scheme parameter.
func (r *Register) SetParam(in Param) error {
	if err := in.Validate(); err != nil {
		return err
	}
	in.Source = clip(in.Source)
	if r.Params == nil {
		r.Params = NewParams()
	}
	r.Params[in.Key] = in
	r.Params.Normalise()
	return nil
}

// ---------- validation ----------

func checkDate(label string, d Date) error {
	if d.Zero() {
		return nil
	}
	if d.Year < earliestYear || d.Year > latestYear {
		return fmt.Errorf("%s in the year %d is not a date this tool will accept", label, d.Year)
	}
	return nil
}

func (l Licence) validate() error {
	for _, c := range []struct {
		label string
		date  Date
	}{
		{"the application date", l.AppliedOn},
		{"the grant date", l.GrantedOn},
		{"the validity date", l.ValidUpTo},
		{"the renewal application date", l.RenewalAppliedOn},
		{"the renewal grant date", l.RenewalGrantedOn},
		{"the next marking-fee date", l.MarkingFeeNextDueOn},
		{"the last marking-fee payment date", l.MarkingFeeLastPaidOn},
	} {
		if err := checkDate(c.label, c.date); err != nil {
			return err
		}
	}
	if !l.GrantedOn.Zero() && !l.ValidUpTo.Zero() && l.ValidUpTo.Before(l.GrantedOn) {
		return fmt.Errorf("the licence cannot be valid up to %s when it was granted on %s", l.ValidUpTo, l.GrantedOn)
	}
	if !l.RenewalGrantedOn.Zero() && l.RenewalAppliedOn.Zero() {
		return fmt.Errorf("a renewal cannot be granted with no application date recorded")
	}
	if !l.RenewalAppliedOn.Zero() && !l.RenewalGrantedOn.Zero() && l.RenewalGrantedOn.Before(l.RenewalAppliedOn) {
		return fmt.Errorf("the renewal cannot have been granted on %s, before it was applied for on %s", l.RenewalGrantedOn, l.RenewalAppliedOn)
	}
	if l.Stage == StageGranted && l.GrantedOn.Zero() && l.CMLNumber == "" && l.ValidUpTo.Zero() {
		return fmt.Errorf("a granted licence needs at least its number, its grant date or its validity date; if nothing has been granted yet, record it as applied for")
	}
	return nil
}

func (p Product) validate() error {
	if p.SKU == "" && p.Name == "" {
		return fmt.Errorf("a product needs an SKU or a name so it can be told apart from the others")
	}
	if err := checkDate("the sample date", p.SampleDrawnOn); err != nil {
		return err
	}
	if err := p.SampleInterval.Validate(); err != nil {
		return err
	}
	return nil
}

func (t TestReport) validate() error {
	for _, c := range []struct {
		label string
		date  Date
	}{
		{"the sample date", t.SampleDrawnOn},
		{"the report date", t.IssuedOn},
		{"the report validity date", t.ValidUpTo},
	} {
		if err := checkDate(c.label, c.date); err != nil {
			return err
		}
	}
	if t.ReportNumber == "" && t.Lab == "" && t.SampleDrawnOn.Zero() && t.IssuedOn.Zero() {
		return fmt.Errorf("a test report needs at least a report number, a laboratory, a sample date or a report date")
	}
	if !t.SampleDrawnOn.Zero() && !t.IssuedOn.Zero() && t.IssuedOn.Before(t.SampleDrawnOn) {
		return fmt.Errorf("the report cannot be dated %s, before the sample was drawn on %s", t.IssuedOn, t.SampleDrawnOn)
	}
	return nil
}

// LastSampleDrawn is the most recent factory sample this product has on record:
// the standalone sample date, or the sample date of any report, whichever is
// later. A zero result means NO SAMPLE RECORDED, and callers report that as its
// own state rather than as a product with nothing due.
func (p Product) LastSampleDrawn() Date {
	latest := p.SampleDrawnOn
	for _, rep := range p.Reports {
		if rep.SampleDrawnOn.Zero() {
			continue
		}
		if latest.Zero() || latest.Before(rep.SampleDrawnOn) {
			latest = rep.SampleDrawnOn
		}
	}
	return latest
}

// NewestReport is the most recently sampled report on the product, whatever it
// says. Reports are stored newest first.
func (p Product) NewestReport() (TestReport, bool) {
	if len(p.Reports) == 0 {
		return TestReport{}, false
	}
	return p.Reports[0], true
}

// NewestConformingReport is the most recently sampled report recorded as
// conforming. A report whose result is awaited, or which records that the
// sample did not conform, is NOT one of these — and the absence of a conforming
// report is reported as "no current conforming report", never as a pass.
func (p Product) NewestConformingReport() (TestReport, bool) {
	for _, rep := range p.Reports {
		if rep.Outcome == OutcomeConforms {
			return rep, true
		}
	}
	return TestReport{}, false
}
