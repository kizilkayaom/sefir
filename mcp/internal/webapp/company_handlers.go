package webapp

import (
	"context"
	"net/http"
	"time"
)

func (s *Server) handleCompanies(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := pagination(w, r)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	items, err := s.store.Companies(ctx, limit+1, offset)
	if err != nil {
		storeError(w, err)
		return
	}
	page(w, items, limit, offset)
}

func (s *Server) handleCompany(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		fail(w, http.StatusBadRequest, "A company UUID is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	company, err := s.store.Company(ctx, id)
	if err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, company)
}
