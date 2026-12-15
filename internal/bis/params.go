package bis

import (
	"fmt"
	"sort"
	"strings"
)

// This file is the ONLY place a scheme figure lives, and every figure in it
// ships EMPTY and UNCONFIRMED.
//
// Licence validity periods, annual marking-fee cycles and factory sample-testing
// frequencies are scheme-specific, product-specific and revised. They are set
// by the Bureau of Indian Standards (Conformity Assessment) Regulations, 2018,
// by the scheme the licence is granted under, and by the Quality Control Order
// covering the goods — not by anything this tool could know about your licence.
//
// So this tool ships no number for any of them. Each parameter is entered by the
// operator from their own licence document or the current scheme, carries its own
// source note and effective date, and stays UNCONFIRMED until the operator says
// they have checked it. Every deadline derived from an unconfirmed parameter is
// stamped DRAFT, and every compliance summary containing one is stamped DRAFT
// too. There is no way to turn that off.
//
// Replacing a guessed number with another guessed number is not an improvement.
// An empty parameter the operator must fill is the correct shipped state.

// ParamKey names one scheme figure. Keys are stable: they appear in the data
// file, in the API and in the provenance line of every alert.
type ParamKey string

const (
	// ParamLicenceValidityMonths is how many months a licence runs for, used
	// ONLY to suggest a validity end date when the operator has not read one off
	// the licence. The date printed on the licence always wins.
	ParamLicenceValidityMonths ParamKey = "licenceValidityMonths"
	// ParamMarkingFeeCycleMonths is the interval between marking-fee payments,
	// used to project the next one from the last one paid.
	ParamMarkingFeeCycleMonths ParamKey = "markingFeeCycleMonths"
	// ParamSampleTestMonths is the interval between factory samples drawn for
	// independent testing, used to project the next test due date from the last
	// sample drawn.
	ParamSampleTestMonths ParamKey = "sampleTestMonths"
	// ParamTestReportValidMonths is how long a test report is treated as
	// current for, used ONLY where the report itself carries no validity date.
	ParamTestReportValidMonths ParamKey = "testReportValidMonths"
)

// MaxParamMonths caps a period at sixty years, so a slipped digit shows up as an
// error rather than as a deadline in the next century.
const MaxParamMonths = 720

// Param is one scheme figure: the number, where the operator got it, when it
// took effect, and whether they have confirmed it against a document.
//
// Months of 0 means NOT SET, which is its own reported state everywhere — never
// "nothing is due".
type Param struct {
	Key ParamKey `json:"key"`
	// Months is the period in whole months. Zero means the operator has not set
	// it. Every consumer of this value must report the not-set case distinctly.
	Months int `json:"months"`
	// Source is the operator's own note on where the figure came from: the
	// licence document, the Quality Control Order, a BIS circular, a letter from
	// the branch office. Shipped empty.
	Source string `json:"source"`
	// EffectiveFrom is the date the operator's figure took effect, from the same
	// document. Shipped unset.
	EffectiveFrom Date `json:"effectiveFrom"`
	// Confirmed is the operator asserting they have checked this figure against
	// their own licence document or the current scheme. Until it is true, every
	// deadline derived from the figure is DRAFT.
	Confirmed bool `json:"confirmed"`
}

// Set reports whether the operator has entered a period at all.
func (p Param) Set() bool { return p.Months > 0 }

// Usable reports whether a deadline may be computed from this parameter without
// the DRAFT stamp: the figure is set, confirmed, and the operator recorded where
// it came from and when it took effect. A "confirmed" figure with no source is
// an assertion with nothing behind it, and the tool does not accept one.
func (p Param) Usable() bool {
	return p.Set() && p.Confirmed && strings.TrimSpace(p.Source) != "" && !p.EffectiveFrom.Zero()
}

// Why explains, in the operator's own terms, what state this parameter is in.
// It goes straight into the provenance line of every alert derived from it.
func (p Param) Why() string {
	label := ParamLabel(p.Key)
	switch {
	case !p.Set():
		return fmt.Sprintf("%s is not set in this tool — nothing has been entered for it, so no deadline can be computed from it", label)
	case !p.Confirmed:
		return fmt.Sprintf("%s is set to %s but is UNCONFIRMED — confirm it against your licence document or the current scheme", label, plural(p.Months, "month", "months"))
	case strings.TrimSpace(p.Source) == "":
		return fmt.Sprintf("%s is set to %s and marked confirmed, but no source was recorded — say which document it came from", label, plural(p.Months, "month", "months"))
	case p.EffectiveFrom.Zero():
		return fmt.Sprintf("%s is set to %s and marked confirmed, but no effective date was recorded — say from when that document applies", label, plural(p.Months, "month", "months"))
	default:
		return fmt.Sprintf("%s is %s, from %q, effective %s, confirmed by you",
			label, plural(p.Months, "month", "months"), p.Source, p.EffectiveFrom)
	}
}

// Validate rejects a parameter that cannot mean anything.
func (p Param) Validate() error {
	if _, ok := paramLabels[p.Key]; !ok {
		return fmt.Errorf("%q is not a parameter this tool keeps", p.Key)
	}
	if p.Months < 0 {
		return fmt.Errorf("%s cannot be a negative number of months", ParamLabel(p.Key))
	}
	if p.Months > MaxParamMonths {
		return fmt.Errorf("%s at %d months is longer than this tool will accept (%d)", ParamLabel(p.Key), p.Months, MaxParamMonths)
	}
	if p.Confirmed && !p.Set() {
		return fmt.Errorf("%s cannot be confirmed while it is empty", ParamLabel(p.Key))
	}
	if len(strings.TrimSpace(p.Source)) > MaxTextLen {
		return fmt.Errorf("the source note for %s is longer than %d characters", ParamLabel(p.Key), MaxTextLen)
	}
	return nil
}

var paramLabels = map[ParamKey]string{
	ParamLicenceValidityMonths: "licence validity period",
	ParamMarkingFeeCycleMonths: "marking-fee cycle",
	ParamSampleTestMonths:      "factory sample-testing interval",
	ParamTestReportValidMonths: "test-report validity period",
}

var paramHelp = map[ParamKey]string{
	ParamLicenceValidityMonths: "How long your BIS licence runs for, in months, as printed on the licence itself. Used only to suggest an end date when you have not entered one; the date on the licence always wins.",
	ParamMarkingFeeCycleMonths: "The interval between marking-fee payments under your scheme, in months. Used to project the next one from the last one you paid.",
	ParamSampleTestMonths:      "How often a sample is drawn at the factory for independent testing under your scheme, in months. Used to project the next test due date from the last sample drawn.",
	ParamTestReportValidMonths: "How long a test report is treated as current for, in months, where the report itself carries no validity date. Leave it unset and this tool will say a report with no validity date has none recorded, rather than guessing one.",
}

// ParamLabel is the operator-facing name of a parameter.
func ParamLabel(k ParamKey) string {
	if label, ok := paramLabels[k]; ok {
		return label
	}
	return string(k)
}

// ParamHelp is the one-paragraph explanation shown beside the field.
func ParamHelp(k ParamKey) string {
	return paramHelp[k]
}

// AllParamKeys lists the parameters in a stable order.
func AllParamKeys() []ParamKey {
	keys := make([]ParamKey, 0, len(paramLabels))
	for k := range paramLabels {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return keys
}

// Params is the whole set, as stored.
type Params map[ParamKey]Param

// NewParams is the shipped state: every figure present as an empty, unconfirmed
// parameter, so the interface can show the operator exactly what has to be
// filled in and nothing reads as a number this tool stands behind.
func NewParams() Params {
	out := make(Params, len(paramLabels))
	for _, key := range AllParamKeys() {
		out[key] = Param{Key: key}
	}
	return out
}

// Normalise fills in any missing key and repairs one loaded from a hand-edited
// data file, so a figure cannot arrive confirmed-but-empty or out of range.
func (p Params) Normalise() {
	for _, key := range AllParamKeys() {
		param := p[key]
		param.Key = key
		if param.Months < 0 {
			param.Months = 0
		}
		if param.Months > MaxParamMonths {
			param.Months = MaxParamMonths
		}
		param.Source = clip(param.Source)
		if !param.Set() {
			param.Confirmed = false
		}
		p[key] = param
	}
	// Drop any key a hand edit invented, so the interface and the data file
	// always agree on what parameters exist.
	for key := range p {
		if _, ok := paramLabels[key]; !ok {
			delete(p, key)
		}
	}
}

// Get returns one parameter, or an empty unconfirmed one for a key that is
// somehow absent — which is the safe answer, because an absent figure is a
// not-set figure and the caller will report it as such.
func (p Params) Get(key ParamKey) Param {
	if param, ok := p[key]; ok {
		param.Key = key
		return param
	}
	return Param{Key: key}
}

// Unconfirmed lists the parameters that are not yet usable, in stable order.
// Anything derived from one of these is DRAFT.
func (p Params) Unconfirmed() []Param {
	out := []Param{}
	for _, key := range AllParamKeys() {
		if param := p.Get(key); !param.Usable() {
			out = append(out, param)
		}
	}
	return out
}

// AllConfirmed reports whether every parameter is set, sourced, dated and
// confirmed. The interface uses it for one plain sentence at the top of the
// page, because an operator who has confirmed three of four figures is still
// working from a draft.
func (p Params) AllConfirmed() bool { return len(p.Unconfirmed()) == 0 }
