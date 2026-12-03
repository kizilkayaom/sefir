package webapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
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

func (s *Server) handleCompanyContacts(w http.ResponseWriter, r *http.Request) {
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
	items, err := s.store.CompanyContacts(ctx, id, limit+1, offset)
	if err != nil {
		storeError(w, err)
		return
	}
	page(w, items, limit, offset)
}

func validateCompanyInput(input CompanyInput) (CompanyInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.WebsiteURL = strings.TrimSpace(input.WebsiteURL)
	input.ContactEmail = strings.TrimSpace(input.ContactEmail)
	input.Sector = strings.TrimSpace(input.Sector)
	input.Summary = strings.TrimSpace(input.Summary)

	for _, field := range []struct {
		name  string
		value string
	}{
		{name: "Company name", value: input.Name},
		{name: "Website URL", value: input.WebsiteURL},
		{name: "Contact email", value: input.ContactEmail},
		{name: "Sector", value: input.Sector},
		{name: "Summary", value: input.Summary},
	} {
		if !utf8.ValidString(field.value) || strings.ContainsRune(field.value, '\x00') {
			return CompanyInput{}, errors.New(field.name + " contains invalid text")
		}
	}

	if length := utf8.RuneCountInString(input.Name); length < 1 || length > 200 {
		return CompanyInput{}, errors.New("Company name must be between 1 and 200 characters")
	}
	if len(input.WebsiteURL) > 2048 {
		return CompanyInput{}, errors.New("Website URL must not exceed 2,048 bytes")
	}
	if input.WebsiteURL != "" {
		website, err := url.Parse(input.WebsiteURL)
		if err != nil || (website.Scheme != "http" && website.Scheme != "https") ||
			website.Hostname() == "" || website.User != nil {
			return CompanyInput{}, errors.New("Website URL must be an absolute HTTP or HTTPS URL with a hostname and no embedded credentials")
		}
	}
	if input.ContactEmail != "" && !validEmail(input.ContactEmail) {
		return CompanyInput{}, errors.New("Enter a valid contact email address without a display name")
	}
	if utf8.RuneCountInString(input.Sector) > 200 {
		return CompanyInput{}, errors.New("Sector must not exceed 200 characters")
	}
	if len(input.Summary) > 10000 {
		return CompanyInput{}, errors.New("Summary must not exceed 10,000 bytes")
	}
	return input, nil
}

func (s *Server) handleCreateCompany(w http.ResponseWriter, r *http.Request) {
	var input CompanyInput
	if !decode(w, r, &input) {
		return
	}
	validated, err := validateCompanyInput(input)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	company, err := s.store.CreateCompany(ctx, validated)
	if err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, company)
}

func (s *Server) handleUpdateCompany(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		fail(w, http.StatusBadRequest, "A company UUID is required")
		return
	}

	var input CompanyInput
	if !decode(w, r, &input) {
		return
	}
	validated, err := validateCompanyInput(input)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	company, err := s.store.UpdateCompany(ctx, id, validated)
	if err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, company)
}

func (s *Server) handleDeleteCompany(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		fail(w, http.StatusBadRequest, "A company UUID is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := s.store.DeleteCompany(ctx, id); err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
