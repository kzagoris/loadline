// Package httpapi exposes the store over JSON. It uses only net/http.
package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/kzagoris/loadline/api/internal/holidays"
	"github.com/kzagoris/loadline/api/internal/store"
)

type Server struct {
	store *store.Store
	log   *slog.Logger
}

func New(s *store.Store, log *slog.Logger) http.Handler {
	srv := &Server{store: s, log: log}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/countries", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, holidays.Countries)
	})

	mux.HandleFunc("GET /api/people", srv.listPeople)
	mux.HandleFunc("POST /api/people", srv.createPerson)
	mux.HandleFunc("PUT /api/people/{id}", srv.updatePerson)

	mux.HandleFunc("GET /api/projects", srv.listProjects)
	mux.HandleFunc("POST /api/projects", srv.createProject)
	mux.HandleFunc("PUT /api/projects/{id}", srv.updateProject)

	mux.HandleFunc("GET /api/allocations", srv.listAllocations)
	mux.HandleFunc("GET /api/allocations/{id}", srv.getAllocation)
	mux.HandleFunc("POST /api/allocations", srv.createAllocation)
	mux.HandleFunc("PUT /api/allocations/{id}", srv.updateAllocation)
	mux.HandleFunc("DELETE /api/allocations/{id}", srv.deleteAllocation)

	mux.HandleFunc("GET /api/time-off", srv.listTimeOff)
	mux.HandleFunc("POST /api/time-off", srv.createTimeOff)
	mux.HandleFunc("DELETE /api/time-off/{id}", srv.deleteTimeOff)

	mux.HandleFunc("GET /api/holidays", srv.listHolidays)

	mux.HandleFunc("GET /api/reports/heatmap", srv.heatmap)
	mux.HandleFunc("GET /api/reports/utilisation", srv.utilisation)

	return srv.logRequests(mux)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		s.log.Info("request", "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "ms", time.Since(start).Milliseconds())
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type errorBody struct {
	Error string `json:"error"`
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	var ve *store.ValidationError
	var ce *store.ConflictError
	switch {
	case errors.As(err, &ce):
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":   "conflict",
			"message": "Someone else changed this allocation after you opened it.",
			"current": ce.Current,
			"changes": ce.Changes,
		})
	case errors.As(err, &ve):
		writeJSON(w, http.StatusBadRequest, errorBody{ve.Msg})
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errorBody{"not found"})
	default:
		s.log.Error("request failed", "err", err)
		writeJSON(w, http.StatusInternalServerError, errorBody{"internal error"})
	}
}

func badRequest(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusBadRequest, errorBody{msg})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		badRequest(w, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		badRequest(w, "invalid id")
		return 0, false
	}
	return id, true
}

func queryInt(r *http.Request, name string) int64 {
	v, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	return v
}

// window reads ?from= and ?to=. Missing values default to a window around
// today. The window is capped at two years to keep reports bounded.
func window(w http.ResponseWriter, r *http.Request, defaultDays int) (store.Date, store.Date, bool) {
	today := store.Today()
	from, to := store.NewDate(today.AddDate(0, 0, -7)), store.NewDate(today.AddDate(0, 0, defaultDays))
	var err error
	if v := r.URL.Query().Get("from"); v != "" {
		if from, err = store.ParseDate(v); err != nil {
			badRequest(w, err.Error())
			return from, to, false
		}
	}
	if v := r.URL.Query().Get("to"); v != "" {
		if to, err = store.ParseDate(v); err != nil {
			badRequest(w, err.Error())
			return from, to, false
		}
	}
	if to.Before(from.Time) {
		badRequest(w, "to is before from")
		return from, to, false
	}
	if to.Sub(from.Time) > 2*366*24*time.Hour {
		badRequest(w, "window is longer than two years")
		return from, to, false
	}
	return from, to, true
}

// user is the name of whoever makes the change. There is no login, so
// the client sends it in a header. It is used only to show who changed a
// row in a conflict.
func user(r *http.Request) string {
	u := r.Header.Get("X-User")
	if len(u) > 80 {
		u = u[:80]
	}
	return u
}
