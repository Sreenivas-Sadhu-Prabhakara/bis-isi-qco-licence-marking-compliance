package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/bis-isi-qco-licence-marking-compliance/internal/bis"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large.
const maxBodyBytes = 2 << 20 // 2 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and no
// outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another tab
	// from reading somebody's licence numbers.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/summary", s.handleSummary)
	s.mux.HandleFunc("GET /api/alerts", s.handleAlerts)
	s.mux.HandleFunc("GET /api/mark", s.handleMark)
	s.mux.HandleFunc("GET /api/schedule.csv", s.handleSchedule)
	s.mux.HandleFunc("GET /api/product-template.csv", s.handleTemplate)

	s.mux.HandleFunc("PUT /api/licence", s.handlePutLicence)
	s.mux.HandleFunc("DELETE /api/licence", s.handleDeleteLicence)
	s.mux.HandleFunc("PUT /api/product", s.handlePutProduct)
	s.mux.HandleFunc("DELETE /api/product", s.handleDeleteProduct)
	s.mux.HandleFunc("POST /api/report", s.handleAddReport)
	s.mux.HandleFunc("DELETE /api/report", s.handleDeleteReport)
	s.mux.HandleFunc("PUT /api/param", s.handlePutParam)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type paramInfo struct {
	Key    bis.ParamKey `json:"key"`
	Label  string       `json:"label"`
	Help   string       `json:"help"`
	Param  bis.Param    `json:"param"`
	Usable bool         `json:"usable"`
	Why    string       `json:"why"`
}

type stateResponse struct {
	Today    bis.Date      `json:"today"`
	DataFile string        `json:"dataFile"`
	Holder   bis.Holder    `json:"holder"`
	Tiers    bis.Tiers     `json:"tiers"`
	Licences []bis.Licence `json:"licences"`
	Products []bis.Product `json:"products"`
	Params   []paramInfo   `json:"params"`
	// AllConfirmed is the one fact the interface shows at the top: whether every
	// scheme figure has been confirmed, or the whole board is a draft.
	AllConfirmed bool `json:"allConfirmed"`
	Defaults     struct {
		Tiers []int `json:"tiers"`
	} `json:"defaults"`
	MarkDisclaimer string `json:"markDisclaimer"`
	Outcomes       []struct {
		Value bis.Outcome `json:"value"`
		Label string      `json:"label"`
	} `json:"outcomes"`
	Stages []struct {
		Value bis.Stage `json:"value"`
		Label string    `json:"label"`
	} `json:"stages"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:          bis.Today(),
		DataFile:       s.store.Path(),
		Licences:       []bis.Licence{},
		Products:       []bis.Product{},
		Params:         []paramInfo{},
		MarkDisclaimer: bis.MarkDisclaimer,
	}
	out.Defaults.Tiers = bis.DefaultTiers().Days()
	for _, o := range []bis.Outcome{bis.OutcomeConforms, bis.OutcomeDoesNotConform, bis.OutcomeAwaited, bis.OutcomeNotRecorded} {
		out.Outcomes = append(out.Outcomes, struct {
			Value bis.Outcome `json:"value"`
			Label string      `json:"label"`
		}{o, o.Label()})
	}
	for _, st := range []bis.Stage{bis.StageGranted, bis.StageAppliedFor} {
		out.Stages = append(out.Stages, struct {
			Value bis.Stage `json:"value"`
			Label string    `json:"label"`
		}{st, st.Label()})
	}

	s.store.Read(func(register *bis.Register) {
		out.Holder = register.Holder
		out.Tiers = register.Tiers
		out.Licences = append(out.Licences, register.Licences...)
		out.Products = append(out.Products, register.Products...)
		for _, key := range bis.AllParamKeys() {
			param := register.Params.Get(key)
			out.Params = append(out.Params, paramInfo{
				Key:    key,
				Label:  bis.ParamLabel(key),
				Help:   bis.ParamHelp(key),
				Param:  param,
				Usable: param.Usable(),
				Why:    param.Why(),
			})
		}
		out.AllConfirmed = register.Params.AllConfirmed()
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out bis.Summary
	s.store.Read(func(register *bis.Register) { out = register.Summarise(asOf) })
	writeJSON(w, http.StatusOK, out)
}

type alertsResponse struct {
	AsOf       bis.Date       `json:"asOf"`
	WithinDays int            `json:"withinDays"`
	Rows       []bis.Deadline `json:"rows"`
	Counts     bis.Counts     `json:"counts"`
	Note       string         `json:"note"`
}

func (s *Server) handleAlerts(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	within := 90
	if raw := strings.TrimSpace(r.URL.Query().Get("withinDays")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 || parsed > bis.MaxTierDays {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a number of days this tool will look ahead", raw))
			return
		}
		within = parsed
	}
	out := alertsResponse{
		AsOf:       asOf,
		WithinDays: within,
		Rows:       []bis.Deadline{},
		Note:       "Lapsed deadlines and records that are NOT RECORDED are always listed, whatever window you choose: a record nobody entered cannot be scheduled out of the way.",
	}
	s.store.Read(func(register *bis.Register) { out.Rows = append(out.Rows, register.Due(asOf, within)...) })
	out.Counts = bis.Count(out.Rows)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleMark(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("product"))
	if id == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("say which product"))
		return
	}
	var out bis.MarkRepresentation
	found := false
	s.store.Read(func(register *bis.Register) {
		product, ok := register.FindProduct(id)
		if !ok {
			return
		}
		found = true
		out = register.MarkFor(product)
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("no product with that reference is on the register"))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSchedule(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// The filename carries no licence number, no factory and no product name:
	// an export sitting in a downloads folder should not name the business.
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="bis-compliance-schedule.csv"`)
	s.store.Read(func(register *bis.Register) {
		_ = bis.WriteScheduleCSV(w, register, asOf)
	})
}

func (s *Server) handleTemplate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="bis-product-template.csv"`)
	_ = bis.WriteProductTemplateCSV(w)
}

// ---------- writes ----------

func (s *Server) handlePutLicence(w http.ResponseWriter, r *http.Request) {
	var in bis.Licence
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// The stage is validated here as well as in the domain, so a select element
	// that submitted its own label text is refused at the boundary rather than
	// being quietly coerced to "granted".
	if _, err := bis.ParseStage(string(in.Stage)); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved bis.Licence
	if err := s.store.Write(func(register *bis.Register) error {
		var err error
		saved, err = register.PutLicence(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteLicence(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(register *bis.Register) error {
		if !register.RemoveLicence(id) {
			return fmt.Errorf("no licence with that reference is on the register")
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

func (s *Server) handlePutProduct(w http.ResponseWriter, r *http.Request) {
	var in bis.Product
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved bis.Product
	if err := s.store.Write(func(register *bis.Register) error {
		var err error
		saved, err = register.PutProduct(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteProduct(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(register *bis.Register) error {
		if !register.RemoveProduct(id) {
			return fmt.Errorf("no product with that reference is on the register")
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

type reportRequest struct {
	ProductID string         `json:"productId"`
	Report    bis.TestReport `json:"report"`
}

func (s *Server) handleAddReport(w http.ResponseWriter, r *http.Request) {
	var in reportRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// Same reason as the stage: an outcome the tool does not know is refused,
	// never coerced, because coercing it towards "conforms" would be the worst
	// bug in this program.
	if _, err := bis.ParseOutcome(string(in.Report.Outcome)); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved bis.Product
	if err := s.store.Write(func(register *bis.Register) error {
		var err error
		saved, err = register.AddReport(strings.TrimSpace(in.ProductID), in.Report)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteReport(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	index, err := strconv.Atoi(strings.TrimSpace(query.Get("index")))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a report position", query.Get("index")))
		return
	}
	var saved bis.Product
	if err := s.store.Write(func(register *bis.Register) error {
		var err error
		saved, err = register.RemoveReport(strings.TrimSpace(query.Get("product")), index)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handlePutParam(w http.ResponseWriter, r *http.Request) {
	var in bis.Param
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *bis.Register) error {
		return register.SetParam(in)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type settingsRequest struct {
	Holder *bis.Holder `json:"holder"`
	Tiers  *bis.Tiers  `json:"tiers"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *bis.Register) error {
		if in.Tiers != nil {
			if err := in.Tiers.Validate(); err != nil {
				return err
			}
			register.Tiers = in.Tiers.Normalise()
		}
		if in.Holder != nil {
			register.Holder = *in.Holder
		}
		register.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

// asOfParam reads the day being asked about. The interface normally leaves it
// off and gets today, but it can be set to look ahead — "where will we stand in
// March?" — or back.
func asOfParam(r *http.Request) (bis.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return bis.Today(), nil
	}
	parsed, err := bis.ParseDate(raw)
	if err != nil {
		return bis.Date{}, err
	}
	if parsed.Zero() {
		return bis.Today(), nil
	}
	return parsed, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
