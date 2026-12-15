package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/bis-isi-qco-licence-marking-compliance/internal/bis"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}}
	return NewServer(store, ui)
}

func call(t *testing.T, s *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	request := httptest.NewRequest(method, path, reader)
	recorder := httptest.NewRecorder()
	s.ServeHTTP(recorder, request)
	return recorder
}

func decode[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(recorder.Body.Bytes(), &out); err != nil {
		t.Fatalf("response is not JSON: %v\n%s", err, recorder.Body.String())
	}
	return out
}

func TestStateShipsEveryParameterEmpty(t *testing.T) {
	s := testServer(t)
	recorder := call(t, s, "GET", "/api/state", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d", recorder.Code)
	}
	out := decode[stateResponse](t, recorder)
	if len(out.Params) != len(bis.AllParamKeys()) {
		t.Fatalf("got %d parameters, want %d", len(out.Params), len(bis.AllParamKeys()))
	}
	for _, p := range out.Params {
		if p.Param.Set() || p.Usable {
			t.Errorf("%s arrives with a value", p.Key)
		}
		if p.Help == "" || p.Label == "" {
			t.Errorf("%s arrives with no label or help", p.Key)
		}
	}
	if out.AllConfirmed {
		t.Error("nothing is confirmed on a fresh register")
	}
	if !strings.Contains(out.MarkDisclaimer, "NOT THE PRESCRIBED") {
		t.Error("the state must carry the mark disclaimer so the interface cannot forget it")
	}
	// Every select option the interface renders must come from here with an
	// explicit value, so the page never submits an option's own label text.
	for _, o := range out.Outcomes {
		if o.Label == "" {
			t.Errorf("outcome %q has no label", o.Value)
		}
	}
	if len(out.Stages) != 2 {
		t.Errorf("got %d stages", len(out.Stages))
	}
}

func TestSecurityHeaders(t *testing.T) {
	s := testServer(t)
	recorder := call(t, s, "GET", "/api/state", nil)
	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	} {
		if got := recorder.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}

func TestLicenceAndProductRoundTrip(t *testing.T) {
	s := testServer(t)

	recorder := call(t, s, "PUT", "/api/licence", bis.Licence{
		Stage:     bis.StageGranted,
		CMLNumber: "CM/L-0000000",
		ValidUpTo: bis.MustParseDate("2027-06-30"),
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	licence := decode[bis.Licence](t, recorder)
	if licence.ID == "" {
		t.Fatal("no reference came back")
	}

	recorder = call(t, s, "PUT", "/api/product", bis.Product{
		SKU:       "TOY-1",
		Name:      "pull-along duck",
		LicenceID: licence.ID,
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	product := decode[bis.Product](t, recorder)

	recorder = call(t, s, "POST", "/api/report", reportRequest{
		ProductID: product.ID,
		Report: bis.TestReport{
			ReportNumber:  "LAB/2026/1",
			Lab:           "the laboratory named on the report",
			SampleDrawnOn: bis.MustParseDate("2026-11-01"),
			IssuedOn:      bis.MustParseDate("2026-11-20"),
			ValidUpTo:     bis.MustParseDate("2027-11-19"),
			Outcome:       bis.OutcomeConforms,
		},
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}

	summary := decode[bis.Summary](t, call(t, s, "GET", "/api/summary?asOf=2027-01-01", nil))
	if summary.ProductsTotal != 1 || summary.Licences != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	if summary.ProductsNoTestReport != 0 {
		t.Errorf("a conforming report was filed: %d", summary.ProductsNoTestReport)
	}
	if summary.ProductsNoStandard != 1 {
		t.Errorf("no standard was recorded against the product: %d", summary.ProductsNoStandard)
	}

	// Removing the licence leaves the product reporting loudly.
	if recorder := call(t, s, "DELETE", "/api/licence?id="+licence.ID, nil); recorder.Code != http.StatusOK {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	summary = decode[bis.Summary](t, call(t, s, "GET", "/api/summary?asOf=2027-01-01", nil))
	if summary.ProductsNoLicence != 1 {
		t.Fatalf("the product must report that its licence is gone: %+v", summary)
	}
}

// The boundary refuses a select element's own label text rather than coercing
// it, in both places where an enumeration arrives.
func TestUnknownEnumerationsAreRefusedAtTheBoundary(t *testing.T) {
	s := testServer(t)

	recorder := call(t, s, "PUT", "/api/licence", map[string]any{
		"stage":     "— choose one —",
		"cmlNumber": "CM/L-1",
		"validUpTo": "2029-01-01",
	})
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("an unknown stage got status %d: %s", recorder.Code, recorder.Body.String())
	}

	product := decode[bis.Product](t, call(t, s, "PUT", "/api/product", bis.Product{SKU: "A"}))
	recorder = call(t, s, "POST", "/api/report", map[string]any{
		"productId": product.ID,
		"report": map[string]any{
			"reportNumber": "R",
			"issuedOn":     "2026-11-20",
			"outcome":      "— select a result —",
		},
	})
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("an unknown outcome got status %d: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "not a test outcome") {
		t.Errorf("the error must say what went wrong: %s", recorder.Body.String())
	}
}

func TestParamEndpointAndDraftStamp(t *testing.T) {
	s := testServer(t)
	licence := decode[bis.Licence](t, call(t, s, "PUT", "/api/licence", bis.Licence{
		Stage:     bis.StageGranted,
		CMLNumber: "CM/L-1",
		GrantedOn: bis.MustParseDate("2026-01-01"),
	}))
	if licence.ID == "" {
		t.Fatal("no licence came back")
	}

	// Set but unconfirmed.
	recorder := call(t, s, "PUT", "/api/param", bis.Param{Key: bis.ParamLicenceValidityMonths, Months: 24})
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	summary := decode[bis.Summary](t, call(t, s, "GET", "/api/summary?asOf=2027-01-01", nil))
	if !summary.Draft {
		t.Fatal("the summary must be DRAFT")
	}

	// Confirming without a source must be refused, not accepted and ignored.
	recorder = call(t, s, "PUT", "/api/param", bis.Param{Key: bis.ParamLicenceValidityMonths, Confirmed: true})
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("confirming an empty figure got status %d", recorder.Code)
	}

	// A figure the tool does not keep is refused.
	recorder = call(t, s, "PUT", "/api/param", map[string]any{"key": "inventedByHand", "months": 3})
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("an unknown parameter got status %d", recorder.Code)
	}
}

func TestAlertsWindowAlwaysKeepsTheUnknowns(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/licence", bis.Licence{Stage: bis.StageGranted, CMLNumber: "CM/L-BARE"})

	out := decode[alertsResponse](t, call(t, s, "GET", "/api/alerts?asOf=2027-01-01&withinDays=1", nil))
	if out.Counts.NotRecorded == 0 {
		t.Fatal("a one-day window must still carry the records nobody entered")
	}
	if !strings.Contains(out.Note, "NOT RECORDED") {
		t.Errorf("note = %q", out.Note)
	}

	if recorder := call(t, s, "GET", "/api/alerts?withinDays=nonsense", nil); recorder.Code != http.StatusBadRequest {
		t.Errorf("a bad window got status %d", recorder.Code)
	}
	if recorder := call(t, s, "GET", "/api/summary?asOf=2026-02-30", nil); recorder.Code != http.StatusBadRequest {
		t.Errorf("an impossible as-of date got status %d", recorder.Code)
	}
}

func TestExportsCarryNoIdentifyingFilename(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/licence", bis.Licence{Stage: bis.StageGranted, CMLNumber: "CM/L-SECRET-0001", ValidUpTo: bis.MustParseDate("2029-01-01")})

	for _, path := range []string{"/api/schedule.csv", "/api/product-template.csv"} {
		recorder := call(t, s, "GET", path, nil)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s: status %d", path, recorder.Code)
		}
		disposition := recorder.Header().Get("Content-Disposition")
		if strings.Contains(disposition, "CM/L") || strings.Contains(disposition, "SECRET") {
			t.Errorf("%s names the business in its filename: %q", path, disposition)
		}
		if !strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/csv") {
			t.Errorf("%s served %q", path, recorder.Header().Get("Content-Type"))
		}
	}
}

func TestMarkEndpoint(t *testing.T) {
	s := testServer(t)
	product := decode[bis.Product](t, call(t, s, "PUT", "/api/product", bis.Product{SKU: "A"}))

	recorder := call(t, s, "GET", "/api/mark?product="+product.ID, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	mark := decode[bis.MarkRepresentation](t, recorder)
	if mark.Ready {
		t.Error("nothing is recorded against this product")
	}
	if !strings.Contains(mark.Disclaimer, "NOT THE PRESCRIBED") {
		t.Error("the disclaimer must come with it")
	}

	if recorder := call(t, s, "GET", "/api/mark?product=sku-nope", nil); recorder.Code != http.StatusNotFound {
		t.Errorf("an unknown product got status %d", recorder.Code)
	}
	if recorder := call(t, s, "GET", "/api/mark", nil); recorder.Code != http.StatusBadRequest {
		t.Errorf("no product got status %d", recorder.Code)
	}
}

func TestSettingsValidateTheTiers(t *testing.T) {
	s := testServer(t)
	tiers := bis.Tiers{NoticeDays: 7, WarnDays: 30, UrgentDays: 90}
	out := decode[stateResponse](t, call(t, s, "PUT", "/api/settings", settingsRequest{Tiers: &tiers}))
	if out.Tiers.NoticeDays != 90 {
		t.Fatalf("the tiers were not sorted widest first: %+v", out.Tiers)
	}

	bad := bis.Tiers{NoticeDays: -4}
	if recorder := call(t, s, "PUT", "/api/settings", settingsRequest{Tiers: &bad}); recorder.Code != http.StatusBadRequest {
		t.Errorf("a negative tier got status %d", recorder.Code)
	}
}

func TestUnknownFieldsAreRefused(t *testing.T) {
	s := testServer(t)
	recorder := call(t, s, "PUT", "/api/licence", map[string]any{"cmlNumber": "X", "validUpTo": "2029-01-01", "somethingElse": 1})
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("an unknown field got status %d: %s", recorder.Code, recorder.Body.String())
	}
}
