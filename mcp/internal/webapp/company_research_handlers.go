package webapp

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
)

func (s *Server) handleCompanyResearchFindings(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		fail(w, http.StatusBadRequest, "A company UUID is required")
		return
	}
	limit, offset, ok := pagination(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	items, err := s.store.CompanyResearchFindings(ctx, id, limit+1, offset)
	if err != nil {
		storeError(w, err)
		return
	}
	page(w, items, limit, offset)
}

func (s *Server) handleSaveCompanyResearch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		fail(w, http.StatusBadRequest, "A company UUID is required")
		return
	}
	var input *SaveCompanyResearchInput
	if !decode(w, r, &input) {
		return
	}
	if input == nil {
		fail(w, http.StatusBadRequest, "Expected one JSON object")
		return
	}
	if err := validateSaveCompanyResearchInput(*input); err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	saved, err := s.store.SaveCompanyResearch(ctx, id, *input)
	if err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": saved})
}

func (s *Server) handleDeleteCompanyResearchFinding(w http.ResponseWriter, r *http.Request) {
	companyID := r.PathValue("id")
	if !uuidPattern.MatchString(companyID) {
		fail(w, http.StatusBadRequest, "A company UUID is required")
		return
	}
	findingID := r.PathValue("finding_id")
	if !uuidPattern.MatchString(findingID) {
		fail(w, http.StatusBadRequest, "A finding UUID is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := s.store.DeleteCompanyResearchFinding(ctx, companyID, findingID); err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleResearchCompany(w http.ResponseWriter, r *http.Request) {
	if errors.Is(r.Context().Err(), context.Canceled) {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	if !uuidPattern.MatchString(id) {
		fail(w, http.StatusBadRequest, "A company UUID is required")
		return
	}
	var input *struct {
		Provider string `json:"provider"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input == nil {
		fail(w, http.StatusBadRequest, "Expected one JSON object")
		return
	}
	switch input.Provider {
	case "", "cohere", "anthropic", "openai", "openrouter":
	default:
		fail(w, http.StatusUnprocessableEntity, "Choose a supported AI provider")
		return
	}
	lookupCtx, cancelLookup := context.WithTimeout(r.Context(), 5*time.Second)
	company, err := s.store.Company(lookupCtx, id)
	if err == nil {
		err = lookupCtx.Err()
	}
	cancelLookup()
	if errors.Is(r.Context().Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		fail(w, http.StatusGatewayTimeout, "Company research timed out. Please try again.")
		return
	}
	if err != nil {
		storeError(w, err)
		return
	}
	if company.WebsiteURL == nil || strings.TrimSpace(*company.WebsiteURL) == "" {
		fail(w, http.StatusUnprocessableEntity, "Add the company's website before researching")
		return
	}
	if _, err := parseCompanyResearchURL(*company.WebsiteURL); err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	select {
	case s.generating <- struct{}{}:
		defer func() { <-s.generating }()
	default:
		fail(w, http.StatusTooManyRequests, "An AI operation is already running. Wait for it to finish.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	result, err := researchCompany(ctx, s.researchClient, s.bridge, company.Name, *company.WebsiteURL, input.Provider)
	if errors.Is(err, context.Canceled) {
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		fail(w, http.StatusGatewayTimeout, "Company research timed out. Please try again.")
		return
	}
	if errors.Is(err, errCompanyResearchProviderUnavailable) {
		fail(w, http.StatusUnprocessableEntity, "The selected AI provider is not configured. Check the installation's AI settings.")
		return
	}
	if err != nil {
		fail(w, http.StatusBadGateway, "Company research failed. Check the company's website and AI provider settings, then try again.")
		return
	}
	writeJSON(w, http.StatusOK, result)
}
