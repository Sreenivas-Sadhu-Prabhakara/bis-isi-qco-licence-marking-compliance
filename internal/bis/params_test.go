package bis

import (
	"strings"
	"testing"
)

// The shipped state has to be empty. A tool that arrives with a guessed validity
// period or testing interval is a tool whose numbers get believed.
func TestShippedParamsAreEmptyAndUnconfirmed(t *testing.T) {
	params := NewParams()
	if len(params) != len(AllParamKeys()) {
		t.Fatalf("NewParams has %d keys, the tool knows %d", len(params), len(AllParamKeys()))
	}
	for _, key := range AllParamKeys() {
		p := params.Get(key)
		if p.Set() {
			t.Errorf("%s ships with %d months; nothing may be seeded", key, p.Months)
		}
		if p.Confirmed {
			t.Errorf("%s ships confirmed", key)
		}
		if p.Source != "" || !p.EffectiveFrom.Zero() {
			t.Errorf("%s ships with a source or an effective date", key)
		}
		if p.Usable() {
			t.Errorf("%s is usable while empty", key)
		}
	}
	if params.AllConfirmed() {
		t.Error("an empty parameter set must not report itself as all confirmed")
	}
	if len(params.Unconfirmed()) != len(AllParamKeys()) {
		t.Error("every shipped parameter is unconfirmed")
	}
}

func TestParamUsableNeedsAllFourThings(t *testing.T) {
	base := Param{Key: ParamSampleTestMonths, Months: 6, Source: "clause 4 of our licence", EffectiveFrom: MustParseDate("2026-04-01"), Confirmed: true}
	if !base.Usable() {
		t.Fatalf("a set, sourced, dated and confirmed figure is usable: %+v", base)
	}

	noMonths := base
	noMonths.Months = 0
	if noMonths.Usable() {
		t.Error("a figure with no period is not usable")
	}

	unconfirmed := base
	unconfirmed.Confirmed = false
	if unconfirmed.Usable() {
		t.Error("an unconfirmed figure is not usable, however well sourced")
	}

	noSource := base
	noSource.Source = "   "
	if noSource.Usable() {
		t.Error("'confirmed' with no source recorded is an assertion with nothing behind it")
	}

	noDate := base
	noDate.EffectiveFrom = Date{}
	if noDate.Usable() {
		t.Error("a figure with no effective date is not usable: these are revised")
	}
}

func TestParamWhyNamesTheState(t *testing.T) {
	notSet := Param{Key: ParamLicenceValidityMonths}
	if !strings.Contains(notSet.Why(), "not set") {
		t.Errorf("Why() for an empty figure = %q", notSet.Why())
	}
	unconfirmed := Param{Key: ParamLicenceValidityMonths, Months: 24}
	if !strings.Contains(unconfirmed.Why(), "UNCONFIRMED") {
		t.Errorf("Why() for an unconfirmed figure must say so: %q", unconfirmed.Why())
	}
	if !strings.Contains(unconfirmed.Why(), "24 months") {
		t.Errorf("Why() must name the figure: %q", unconfirmed.Why())
	}
	full := Param{Key: ParamLicenceValidityMonths, Months: 24, Source: "the licence", EffectiveFrom: MustParseDate("2026-01-01"), Confirmed: true}
	why := full.Why()
	for _, want := range []string{"24 months", "the licence", "2026-01-01", "confirmed by you"} {
		if !strings.Contains(why, want) {
			t.Errorf("Why() = %q, missing %q", why, want)
		}
	}
}

func TestParamValidate(t *testing.T) {
	if err := (Param{Key: "madeUp", Months: 1}).Validate(); err == nil {
		t.Error("a parameter this tool does not keep must be refused")
	}
	if err := (Param{Key: ParamSampleTestMonths, Months: -1}).Validate(); err == nil {
		t.Error("a negative period must be refused")
	}
	if err := (Param{Key: ParamSampleTestMonths, Months: MaxParamMonths + 1}).Validate(); err == nil {
		t.Error("an absurd period must be refused")
	}
	if err := (Param{Key: ParamSampleTestMonths, Confirmed: true}).Validate(); err == nil {
		t.Error("an empty figure cannot be confirmed")
	}
	if err := (Param{Key: ParamSampleTestMonths, Months: 6, Source: strings.Repeat("x", MaxTextLen+1)}).Validate(); err == nil {
		t.Error("an oversized source note must be refused")
	}
}

func TestParamsNormaliseRepairsAHandEditedFile(t *testing.T) {
	params := Params{
		ParamSampleTestMonths:      {Key: ParamSampleTestMonths, Months: -4, Confirmed: true},
		ParamLicenceValidityMonths: {Key: ParamLicenceValidityMonths, Months: MaxParamMonths + 50, Confirmed: true},
		"inventedByHand":           {Months: 3, Confirmed: true},
	}
	params.Normalise()

	if _, ok := params["inventedByHand"]; ok {
		t.Error("a key invented by a hand edit must be dropped")
	}
	if p := params.Get(ParamSampleTestMonths); p.Months != 0 || p.Confirmed {
		t.Errorf("a negative period must become not-set and unconfirmed, got %+v", p)
	}
	if p := params.Get(ParamLicenceValidityMonths); p.Months != MaxParamMonths {
		t.Errorf("an over-range period must be clamped, got %d", p.Months)
	}
	for _, key := range AllParamKeys() {
		if _, ok := params[key]; !ok {
			t.Errorf("Normalise must fill in the missing key %s", key)
		}
	}
}

func TestEveryParamHasALabelAndHelp(t *testing.T) {
	for _, key := range AllParamKeys() {
		if ParamLabel(key) == string(key) {
			t.Errorf("%s has no operator-facing label", key)
		}
		if strings.TrimSpace(ParamHelp(key)) == "" {
			t.Errorf("%s has no help text, so nobody knows what to put in it", key)
		}
	}
}
