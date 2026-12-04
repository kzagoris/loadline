package httpapi

import (
	"net/http"
	"strconv"

	"github.com/kzagoris/loadline/api/internal/store"
)

func (s *Server) listPeople(w http.ResponseWriter, r *http.Request) {
	people, err := s.store.ListPeople(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, people)
}

func (s *Server) createPerson(w http.ResponseWriter, r *http.Request) {
	var p store.Person
	if !decode(w, r, &p) {
		return
	}
	out, err := s.store.CreatePerson(r.Context(), p)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) updatePerson(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var p store.Person
	if !ok || !decode(w, r, &p) {
		return
	}
	p.ID = id
	out, err := s.store.UpdatePerson(r.Context(), p)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := s.store.ListProjects(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, projects)
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var p store.Project
	if !decode(w, r, &p) {
		return
	}
	out, err := s.store.CreateProject(r.Context(), p)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var p store.Project
	if !ok || !decode(w, r, &p) {
		return
	}
	p.ID = id
	out, err := s.store.UpdateProject(r.Context(), p)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) listAllocations(w http.ResponseWriter, r *http.Request) {
	from, to, ok := window(w, r, 90)
	if !ok {
		return
	}
	list, err := s.store.ListAllocations(r.Context(), store.AllocationFilter{
		PersonID: queryInt(r, "person_id"), ProjectID: queryInt(r, "project_id"), From: from, To: to,
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) getAllocation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := s.store.GetAllocation(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) createAllocation(w http.ResponseWriter, r *http.Request) {
	var a store.Allocation
	if !decode(w, r, &a) {
		return
	}
	out, err := s.store.CreateAllocation(r.Context(), a, user(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// updateAllocation expects the body to carry the version the client read.
// A stale version returns 409 with the current row and the changed fields.
func (s *Server) updateAllocation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var a store.Allocation
	if !ok || !decode(w, r, &a) {
		return
	}
	if a.Version <= 0 {
		badRequest(w, "version is required")
		return
	}
	a.ID = id
	out, err := s.store.UpdateAllocation(r.Context(), a, user(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteAllocation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	version, err := strconv.Atoi(r.URL.Query().Get("version"))
	if err != nil || version <= 0 {
		badRequest(w, "version query parameter is required")
		return
	}
	if err := s.store.DeleteAllocation(r.Context(), id, version); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listTimeOff(w http.ResponseWriter, r *http.Request) {
	from, to, ok := window(w, r, 365)
	if !ok {
		return
	}
	list, err := s.store.ListTimeOff(r.Context(), queryInt(r, "person_id"), from, to)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createTimeOff(w http.ResponseWriter, r *http.Request) {
	var t store.TimeOff
	if !decode(w, r, &t) {
		return
	}
	out, err := s.store.CreateTimeOff(r.Context(), t)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) deleteTimeOff(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteTimeOff(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listHolidays(w http.ResponseWriter, r *http.Request) {
	from, to, ok := window(w, r, 365)
	if !ok {
		return
	}
	list, err := s.store.ListHolidays(r.Context(), r.URL.Query().Get("country"), from, to)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) heatmap(w http.ResponseWriter, r *http.Request) {
	from, to, ok := window(w, r, 7*16)
	if !ok {
		return
	}
	hm, err := s.store.Heatmap(r.Context(), from, to)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, hm)
}

func (s *Server) utilisation(w http.ResponseWriter, r *http.Request) {
	from, to, ok := window(w, r, 30)
	if !ok {
		return
	}
	rep, err := s.store.Utilisation(r.Context(), from, to)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}
