package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestHandleCompanies(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	created := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	companies := make([]Company, 101)
	for i := range companies {
		company := Company{
			CompanyID: fmt.Sprintf("%08x-0000-4000-8000-000000000001", i+1),
			Name:      fmt.Sprintf("Company %d", i+1),
			CreatedAt: created.Add(-time.Duration(i) * time.Hour),
		}
		company.UpdatedAt = company.CreatedAt.Add(time.Minute)
		if i != 1 {
			website := fmt.Sprintf("https://example.com/company-%d", i+1)
			email := fmt.Sprintf("company-%d@example.com", i+1)
			sector := fmt.Sprintf("Software tools %d", i+1)
			summary := fmt.Sprintf("Fictional résumé tools.\nCompany %d.", i+1)
			company.WebsiteURL = &website
			company.ContactEmail = &email
			company.Sector = &sector
			company.Summary = &summary
		}
		companies[i] = company
	}
	for _, test := range []struct {
		name    string
		query   string
		items   []Company
		limit   int
		offset  int
		count   int
		hasMore bool
	}{
		{name: "defaults", items: companies[:2], limit: 25, count: 2},
		{name: "next page exists", query: "?limit=2&offset=10", items: companies[:3], limit: 2, offset: 10, count: 2, hasMore: true},
		{name: "last page", query: "?limit=2&offset=2", items: companies[2:3], limit: 2, offset: 2, count: 1},
		{name: "empty page", query: "?limit=2&offset=3", limit: 2, offset: 3},
		{name: "maximum limit", query: "?limit=100", items: companies, limit: 100, count: 100, hasMore: true},
		{name: "maximum offset", query: "?offset=1000000", limit: 25, offset: 1000000},
		{name: "account parameter cannot change owner", query: "?account_id=" + testID, items: companies[:1], limit: 25, count: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			store.companies = test.items
			calls := store.companiesCalls
			before := time.Now()
			response := request(server, "GET", "/api/companies"+test.query, "", cookie, "")
			if response.Code != http.StatusOK {
				t.Fatalf("list companies: %d %s", response.Code, response.Body.String())
			}
			var result struct {
				Items      []Company `json:"items"`
				HasMore    bool      `json:"has_more"`
				Offset     int       `json:"offset"`
				NextOffset int       `json:"next_offset"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Items == nil || len(result.Items) != test.count || result.HasMore != test.hasMore ||
				result.Offset != test.offset || result.NextOffset != test.offset+test.count {
				t.Fatalf("unexpected page: %s", response.Body.String())
			}
			for i, got := range result.Items {
				want := test.items[i]
				if got.CompanyID != want.CompanyID || got.Name != want.Name ||
					!got.CreatedAt.Equal(want.CreatedAt) || !got.UpdatedAt.Equal(want.UpdatedAt) {
					t.Fatalf("company %d metadata or order changed: %+v, want %+v", i, got, want)
				}
				for _, field := range []struct {
					name string
					got  *string
					want *string
				}{
					{name: "website", got: got.WebsiteURL, want: want.WebsiteURL},
					{name: "email", got: got.ContactEmail, want: want.ContactEmail},
					{name: "sector", got: got.Sector, want: want.Sector},
					{name: "summary", got: got.Summary, want: want.Summary},
				} {
					if field.want == nil {
						if field.got != nil {
							t.Fatalf("company %d %s should be null, got %q", i, field.name, *field.got)
						}
					} else if field.got == nil || *field.got != *field.want {
						t.Fatalf("company %d %s differs from expected %q", i, field.name, *field.want)
					}
				}
			}
			if store.companiesCalls != calls+1 || store.limit != test.limit+1 || store.offset != test.offset || store.companiesAccountID != accountID {
				t.Fatalf("wrong storage request: account=%s limit=%d offset=%d calls=%d", store.companiesAccountID, store.limit, store.offset, store.companiesCalls)
			}
			if store.companiesDeadline.Before(before.Add(5*time.Second)) || store.companiesDeadline.After(time.Now().Add(5*time.Second)) {
				t.Fatal("storage did not receive a five-second deadline")
			}
		})
	}
}

func TestHandleCompaniesRejectsInvalidPagination(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	for _, query := range []string{
		"limit=0", "limit=-1", "limit=101", "limit=invalid", "limit=1.5",
		"limit=999999999999999999999", "offset=-1", "offset=1000001", "offset=invalid",
		"offset=1.5", "offset=999999999999999999999",
	} {
		t.Run(query, func(t *testing.T) {
			response := request(server, "GET", "/api/companies?"+query, "", cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusBadRequest || len(result) != 1 ||
				result["error"] != "Invalid pagination" || store.companiesCalls != 0 {
				t.Fatalf("invalid pagination reached storage or returned the wrong error: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestHandleCompaniesRequiresActiveSession(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	expiredCookie := &http.Cookie{Name: "sefir_session", Value: "expired-company-session"}
	expired := server.sessions[cookie.Value]
	expired.Expires = time.Now().Add(-time.Minute)
	server.sessions[expiredCookie.Value] = expired
	for _, test := range []struct {
		name            string
		cookie          *http.Cookie
		requestDeletion bool
		status          int
		message         string
	}{
		{name: "missing session", status: http.StatusUnauthorized, message: "Sign in to continue"},
		{
			name: "unknown session", cookie: &http.Cookie{Name: "sefir_session", Value: "unknown"},
			status: http.StatusUnauthorized, message: "Sign in to continue",
		},
		{name: "expired session", cookie: expiredCookie, status: http.StatusUnauthorized, message: "Sign in to continue"},
		{name: "deleting account", cookie: cookie, requestDeletion: true, status: http.StatusNotFound, message: "Record not found"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.requestDeletion {
				if err := server.accounts.RequestDeletion(context.Background(), accountID); err != nil {
					t.Fatal(err)
				}
			}
			response := request(server, "GET", "/api/companies", "", test.cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 ||
				result["error"] != test.message || store.companiesCalls != 0 {
				t.Fatalf("inactive session reached storage or returned the wrong error: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestHandleCompaniesHandlesStoreErrors(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	store.companies = []Company{{CompanyID: testID, Name: "Private company details"}}
	for _, test := range []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{name: "not found", err: pgx.ErrNoRows, status: http.StatusNotFound, message: "Record not found"},
		{
			name: "database failure", err: errors.New("private database details"),
			status: http.StatusServiceUnavailable, message: "Database operation failed. Please try again.",
		},
		{
			name: "timeout", err: context.DeadlineExceeded,
			status: http.StatusServiceUnavailable, message: "Database operation failed. Please try again.",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store.err = test.err
			calls := store.companiesCalls
			response := request(server, "GET", "/api/companies", "", cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 ||
				result["error"] != test.message || store.companiesCalls != calls+1 {
				t.Fatalf("unexpected error response or storage call count: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestHandleCompany(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	created := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	website := "https://example.com/products"
	email := "contact@example.com"
	sector := "Software tools"
	summary := "Builds résumé tools.\nSupports small teams."
	populated := Company{
		CompanyID: testID, Name: "Example Systems", WebsiteURL: &website,
		ContactEmail: &email, Sector: &sector, Summary: &summary,
		CreatedAt: created, UpdatedAt: created.Add(time.Hour),
	}
	for _, test := range []struct {
		name    string
		query   string
		company Company
	}{
		{name: "populated optional fields", company: populated},
		{
			name: "null optional fields",
			company: Company{
				CompanyID: "22222222-2222-4222-8222-222222222222", Name: "Minimal company",
				CreatedAt: created.Add(24 * time.Hour), UpdatedAt: created.Add(25 * time.Hour),
			},
		},
		{name: "account parameter cannot change owner", query: "?account_id=" + testID, company: populated},
	} {
		t.Run(test.name, func(t *testing.T) {
			store.company = test.company
			calls := store.companyLookupCalls
			before := time.Now()
			response := request(server, "GET", "/api/companies/"+test.company.CompanyID+test.query, "", cookie, "")
			if response.Code != http.StatusOK {
				t.Fatalf("get company: %d %s", response.Code, response.Body.String())
			}
			var got Company
			if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			want := test.company
			if got.CompanyID != want.CompanyID || got.Name != want.Name ||
				!got.CreatedAt.Equal(want.CreatedAt) || !got.UpdatedAt.Equal(want.UpdatedAt) {
				t.Fatalf("company metadata = %+v, want %+v", got, want)
			}
			for _, field := range []struct {
				name string
				got  *string
				want *string
			}{
				{name: "website", got: got.WebsiteURL, want: want.WebsiteURL},
				{name: "email", got: got.ContactEmail, want: want.ContactEmail},
				{name: "sector", got: got.Sector, want: want.Sector},
				{name: "summary", got: got.Summary, want: want.Summary},
			} {
				if field.want == nil {
					if field.got != nil {
						t.Fatalf("company %s should be null, got %q", field.name, *field.got)
					}
				} else if field.got == nil || *field.got != *field.want {
					t.Fatalf("company %s differs from expected %q", field.name, *field.want)
				}
			}
			if store.companyLookupID != want.CompanyID || store.companyLookupAccountID != accountID || store.companyLookupCalls != calls+1 {
				t.Fatalf("wrong storage request: id=%s account=%s calls=%d", store.companyLookupID, store.companyLookupAccountID, store.companyLookupCalls)
			}
			if store.companyLookupDeadline.Before(before.Add(5*time.Second)) || store.companyLookupDeadline.After(time.Now().Add(5*time.Second)) {
				t.Fatal("storage did not receive a five-second deadline")
			}
		})
	}
}

func TestHandleCreateCompany(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	created := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	website := "https://example.com/products"
	email := "contact@example.com"
	sector := "Software tools"
	summary := "Builds résumé tools.\n  Supports small teams."
	for _, test := range []struct {
		name    string
		body    map[string]string
		input   CompanyInput
		company Company
	}{
		{
			name: "populated fields are trimmed",
			body: map[string]string{
				"name":          " \tExample Systems\n ",
				"website_url":   " \t" + website + "\n ",
				"contact_email": " \t" + email + "\n ",
				"sector":        " \t" + sector + "\n ",
				"summary":       " \n" + summary + "\t ",
			},
			input: CompanyInput{
				Name: "Example Systems", WebsiteURL: website, ContactEmail: email,
				Sector: sector, Summary: summary,
			},
			company: Company{
				CompanyID: testID, Name: "Example Systems", WebsiteURL: &website,
				ContactEmail: &email, Sector: &sector, Summary: &summary,
				CreatedAt: created, UpdatedAt: created,
			},
		},
		{
			name:  "name only",
			body:  map[string]string{"name": "Minimal company"},
			input: CompanyInput{Name: "Minimal company"},
			company: Company{
				CompanyID: "22222222-2222-4222-8222-222222222222", Name: "Minimal company",
				CreatedAt: created.Add(time.Hour), UpdatedAt: created.Add(time.Hour),
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			body, err := json.Marshal(test.body)
			if err != nil {
				t.Fatal(err)
			}
			store.company = test.company
			calls := store.companyCreateCalls
			before := time.Now()
			response := request(server, "POST", "/api/companies", string(body), cookie, csrf)
			after := time.Now()
			if response.Code != http.StatusCreated {
				t.Fatalf("create company: %d %s", response.Code, response.Body.String())
			}
			var got Company
			if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			want := test.company
			if got.CompanyID != want.CompanyID || got.Name != want.Name ||
				!got.CreatedAt.Equal(want.CreatedAt) || !got.UpdatedAt.Equal(want.UpdatedAt) {
				t.Fatalf("company metadata = %+v, want %+v", got, want)
			}
			for _, field := range []struct {
				name string
				got  *string
				want *string
			}{
				{name: "website", got: got.WebsiteURL, want: want.WebsiteURL},
				{name: "email", got: got.ContactEmail, want: want.ContactEmail},
				{name: "sector", got: got.Sector, want: want.Sector},
				{name: "summary", got: got.Summary, want: want.Summary},
			} {
				if field.want == nil {
					if field.got != nil {
						t.Fatalf("company %s should be null, got %q", field.name, *field.got)
					}
				} else if field.got == nil || *field.got != *field.want {
					t.Fatalf("company %s differs from expected %q", field.name, *field.want)
				}
			}
			if store.companyCreateInput != test.input {
				t.Fatalf("storage input = %+v, want %+v", store.companyCreateInput, test.input)
			}
			if store.companyCreateAccountID != accountID || store.companyCreateCalls != calls+1 {
				t.Fatalf("wrong storage request: account=%s calls=%d", store.companyCreateAccountID, store.companyCreateCalls)
			}
			if store.companyCreateDeadline.Before(before.Add(5*time.Second)) || store.companyCreateDeadline.After(after.Add(5*time.Second)) {
				t.Fatal("storage did not receive a five-second deadline")
			}
		})
	}
}

func TestHandleCreateCompanyRejectsInvalidInput(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, test := range []struct {
		name    string
		input   CompanyInput
		message string
	}{
		{
			name:    "empty name",
			input:   CompanyInput{},
			message: "Company name must be between 1 and 200 characters",
		},
		{
			name:    "whitespace name",
			input:   CompanyInput{Name: " \t\n\u2003 "},
			message: "Company name must be between 1 and 200 characters",
		},
		{
			name:    "name exceeds character limit",
			input:   CompanyInput{Name: strings.Repeat("é", 201)},
			message: "Company name must be between 1 and 200 characters",
		},
		{
			name:    "relative website",
			input:   CompanyInput{Name: "Example Systems", WebsiteURL: "/products"},
			message: "Website URL must be an absolute HTTP or HTTPS URL with a hostname and no embedded credentials",
		},
		{
			name:    "unsupported website scheme",
			input:   CompanyInput{Name: "Example Systems", WebsiteURL: "ftp://example.com/products"},
			message: "Website URL must be an absolute HTTP or HTTPS URL with a hostname and no embedded credentials",
		},
		{
			name:    "website credentials",
			input:   CompanyInput{Name: "Example Systems", WebsiteURL: "https://user:password@example.com/products"},
			message: "Website URL must be an absolute HTTP or HTTPS URL with a hostname and no embedded credentials",
		},
		{
			name: "website exceeds byte limit",
			input: CompanyInput{
				Name: "Example Systems", WebsiteURL: "https://example.com/" + strings.Repeat("a", 2049-len("https://example.com/")),
			},
			message: "Website URL must not exceed 2,048 bytes",
		},
		{
			name:    "invalid email",
			input:   CompanyInput{Name: "Example Systems", ContactEmail: "not-an-email"},
			message: "Enter a valid contact email address without a display name",
		},
		{
			name:    "email display name",
			input:   CompanyInput{Name: "Example Systems", ContactEmail: "Person <person@example.com>"},
			message: "Enter a valid contact email address without a display name",
		},
		{
			name:    "sector exceeds character limit",
			input:   CompanyInput{Name: "Example Systems", Sector: strings.Repeat("é", 201)},
			message: "Sector must not exceed 200 characters",
		},
		{
			name:    "summary exceeds byte limit",
			input:   CompanyInput{Name: "Example Systems", Summary: strings.Repeat("é", 5000) + "a"},
			message: "Summary must not exceed 10,000 bytes",
		},
		{
			name:    "name contains NUL",
			input:   CompanyInput{Name: "Example\x00Systems"},
			message: "Company name contains invalid text",
		},
		{
			name:    "website contains NUL",
			input:   CompanyInput{Name: "Example Systems", WebsiteURL: "https://example.com/\x00products"},
			message: "Website URL contains invalid text",
		},
		{
			name:    "email contains NUL",
			input:   CompanyInput{Name: "Example Systems", ContactEmail: "person\x00@example.com"},
			message: "Contact email contains invalid text",
		},
		{
			name:    "sector contains NUL",
			input:   CompanyInput{Name: "Example Systems", Sector: "Software\x00tools"},
			message: "Sector contains invalid text",
		},
		{
			name:    "summary contains NUL",
			input:   CompanyInput{Name: "Example Systems", Summary: "Builds\x00software tools."},
			message: "Summary contains invalid text",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			body, err := json.Marshal(test.input)
			if err != nil {
				t.Fatal(err)
			}
			response := request(server, "POST", "/api/companies", string(body), cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusUnprocessableEntity || len(result) != 1 ||
				result["error"] != test.message || store.companyCreateCalls != 0 {
				t.Fatalf("invalid company input reached storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyCreateCalls)
			}
		})
	}
}

func TestHandleCreateCompanyRejectsMalformedRequest(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, test := range []struct {
		name        string
		body        string
		contentType string
		status      int
		message     string
	}{
		{
			name: "empty body", contentType: "application/json",
			status: http.StatusBadRequest, message: "Invalid request body",
		},
		{
			name: "invalid JSON", body: "{", contentType: "application/json",
			status: http.StatusBadRequest, message: "Invalid request body",
		},
		{
			name: "unknown field", body: `{"name":"Example","account_id":"other"}`, contentType: "application/json",
			status: http.StatusBadRequest, message: "Invalid request body",
		},
		{
			name: "wrong field type", body: `{"name":123}`, contentType: "application/json",
			status: http.StatusBadRequest, message: "Invalid request body",
		},
		{
			name: "multiple JSON objects", body: `{"name":"Example"} {}`, contentType: "application/json",
			status: http.StatusBadRequest, message: "Expected one JSON object",
		},
		{
			name: "oversized body", body: `{"name":"Example","summary":"` + strings.Repeat("x", 1<<20) + `"}`,
			contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body",
		},
		{
			name: "missing content type", body: `{"name":"Example"}`,
			status: http.StatusUnsupportedMediaType, message: "Send application/json",
		},
		{
			name: "wrong content type", body: `{"name":"Example"}`, contentType: "text/plain",
			status: http.StatusUnsupportedMediaType, message: "Send application/json",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "http://localhost:8080/api/companies", strings.NewReader(test.body))
			r.RemoteAddr = "127.0.0.1:12345"
			r.Header.Set("Origin", "http://localhost:8080")
			if test.contentType != "" {
				r.Header.Set("Content-Type", test.contentType)
			}
			r.Header.Set("X-CSRF-Token", csrf)
			r.AddCookie(cookie)
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, r)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 ||
				result["error"] != test.message || store.companyCreateCalls != 0 {
				t.Fatalf("malformed company request reached storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyCreateCalls)
			}
		})
	}
}

func TestHandleCreateCompanyRequiresActiveSession(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	expiredCookie := &http.Cookie{Name: cookie.Name, Value: "expired-company-create-session"}
	expired := server.sessions[cookie.Value]
	expired.Expires = time.Now().Add(-time.Minute)
	server.sessions[expiredCookie.Value] = expired
	for _, test := range []struct {
		name            string
		cookie          *http.Cookie
		requestDeletion bool
		status          int
		message         string
	}{
		{name: "missing session", status: http.StatusUnauthorized, message: "Sign in to continue"},
		{
			name: "unknown session", cookie: &http.Cookie{Name: cookie.Name, Value: "unknown"},
			status: http.StatusUnauthorized, message: "Sign in to continue",
		},
		{name: "expired session", cookie: expiredCookie, status: http.StatusUnauthorized, message: "Sign in to continue"},
		{name: "deleting account", cookie: cookie, requestDeletion: true, status: http.StatusNotFound, message: "Record not found"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.requestDeletion {
				if err := server.accounts.RequestDeletion(context.Background(), accountID); err != nil {
					t.Fatal(err)
				}
			}
			response := request(server, "POST", "/api/companies", `{"name":"Example Systems"}`, test.cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 ||
				result["error"] != test.message || store.companyCreateCalls != 0 {
				t.Fatalf("inactive session reached company creation storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyCreateCalls)
			}
		})
	}
}

func TestHandleCreateCompanyRequiresCSRFAndOrigin(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, test := range []struct {
		name   string
		csrf   string
		origin string
	}{
		{name: "missing CSRF token", origin: "http://localhost:8080"},
		{name: "incorrect CSRF token", csrf: "incorrect", origin: "http://localhost:8080"},
		{name: "missing origin", csrf: csrf},
		{name: "incorrect origin", csrf: csrf, origin: "https://other.example"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "http://localhost:8080/api/companies", strings.NewReader(`{"name":"Example Systems"}`))
			r.RemoteAddr = "127.0.0.1:12345"
			r.Header.Set("Content-Type", "application/json")
			if test.origin != "" {
				r.Header.Set("Origin", test.origin)
			}
			if test.csrf != "" {
				r.Header.Set("X-CSRF-Token", test.csrf)
			}
			r.AddCookie(cookie)
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, r)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusForbidden || len(result) != 1 ||
				result["error"] != "Session validation failed. Refresh and try again." || store.companyCreateCalls != 0 {
				t.Fatalf("invalid CSRF token or origin reached company creation storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyCreateCalls)
			}
		})
	}
}

func TestHandleCreateCompanyHandlesStoreErrors(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	store.company = Company{CompanyID: testID, Name: "Private company details"}
	for _, test := range []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{name: "not found", err: pgx.ErrNoRows, status: http.StatusNotFound, message: "Record not found"},
		{
			name: "database failure", err: errors.New("private database details"),
			status: http.StatusServiceUnavailable, message: "Database operation failed. Please try again.",
		},
		{
			name: "timeout", err: context.DeadlineExceeded,
			status: http.StatusServiceUnavailable, message: "Database operation failed. Please try again.",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store.err = test.err
			calls := store.companyCreateCalls
			response := request(server, "POST", "/api/companies", `{"name":" Example Systems "}`, cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 || result["error"] != test.message {
				t.Fatalf("unexpected company creation error response: %d %s", response.Code, response.Body.String())
			}
			if store.companyCreateCalls != calls+1 || store.companyCreateAccountID != accountID ||
				store.companyCreateInput != (CompanyInput{Name: "Example Systems"}) {
				t.Fatalf("wrong storage request: input=%+v account=%s calls=%d", store.companyCreateInput, store.companyCreateAccountID, store.companyCreateCalls)
			}
		})
	}
}

func TestHandleUpdateCompany(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	created := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	website := "https://example.com/products"
	email := "contact@example.com"
	sector := "Software tools"
	summary := "Builds résumé tools.\n  Supports small teams."
	populated := Company{
		CompanyID: testID, Name: "Updated Systems", WebsiteURL: &website,
		ContactEmail: &email, Sector: &sector, Summary: &summary,
		CreatedAt: created, UpdatedAt: created.Add(time.Hour),
	}
	cleared := Company{
		CompanyID: "22222222-2222-4222-8222-222222222222", Name: "Updated Systems",
		CreatedAt: created, UpdatedAt: created.Add(2 * time.Hour),
	}
	for _, test := range []struct {
		name    string
		query   string
		body    map[string]string
		input   CompanyInput
		company Company
	}{
		{
			name: "populated fields are trimmed",
			body: map[string]string{
				"name": " \tUpdated Systems\n ", "website_url": " \t" + website + "\n ",
				"contact_email": " \t" + email + "\n ", "sector": " \t" + sector + "\n ",
				"summary": " \n" + summary + "\t ",
			},
			input: CompanyInput{
				Name: "Updated Systems", WebsiteURL: website, ContactEmail: email, Sector: sector, Summary: summary,
			},
			company: populated,
		},
		{
			name: "blank optional fields are cleared",
			body: map[string]string{
				"name": "Updated Systems", "website_url": " \t", "contact_email": "",
				"sector": "\n ", "summary": " \t\n ",
			},
			input: CompanyInput{Name: "Updated Systems"}, company: cleared,
		},
		{
			name: "omitted optional fields are cleared", body: map[string]string{"name": "Updated Systems"},
			input: CompanyInput{Name: "Updated Systems"}, company: cleared,
		},
		{
			name: "account parameter cannot change owner", query: "?account_id=" + testID,
			body:  map[string]string{"name": "Updated Systems"},
			input: CompanyInput{Name: "Updated Systems"}, company: cleared,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			body, err := json.Marshal(test.body)
			if err != nil {
				t.Fatal(err)
			}
			store.company = test.company
			calls := store.companyUpdateCalls
			before := time.Now()
			response := request(server, "PUT", "/api/companies/"+test.company.CompanyID+test.query, string(body), cookie, csrf)
			after := time.Now()
			if response.Code != http.StatusOK {
				t.Fatalf("update company: %d %s", response.Code, response.Body.String())
			}
			var got Company
			if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			want := test.company
			if got.CompanyID != want.CompanyID || got.Name != want.Name ||
				!got.CreatedAt.Equal(want.CreatedAt) || !got.UpdatedAt.Equal(want.UpdatedAt) {
				t.Fatalf("company metadata = %+v, want %+v", got, want)
			}
			for _, field := range []struct {
				name string
				got  *string
				want *string
			}{
				{name: "website", got: got.WebsiteURL, want: want.WebsiteURL},
				{name: "email", got: got.ContactEmail, want: want.ContactEmail},
				{name: "sector", got: got.Sector, want: want.Sector},
				{name: "summary", got: got.Summary, want: want.Summary},
			} {
				if field.want == nil {
					if field.got != nil {
						t.Fatalf("company %s should be null, got %q", field.name, *field.got)
					}
				} else if field.got == nil || *field.got != *field.want {
					t.Fatalf("company %s differs from expected %q", field.name, *field.want)
				}
			}
			if store.companyUpdateInput != test.input {
				t.Fatalf("storage input = %+v, want %+v", store.companyUpdateInput, test.input)
			}
			if store.companyUpdateID != want.CompanyID || store.companyUpdateAccountID != accountID || store.companyUpdateCalls != calls+1 {
				t.Fatalf("wrong storage request: id=%s account=%s calls=%d", store.companyUpdateID, store.companyUpdateAccountID, store.companyUpdateCalls)
			}
			if store.companyUpdateDeadline.Before(before.Add(5*time.Second)) || store.companyUpdateDeadline.After(after.Add(5*time.Second)) {
				t.Fatal("storage did not receive a five-second deadline")
			}
		})
	}
}

func TestHandleUpdateCompanyRejectsInvalidID(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, id := range []string{
		"not-a-uuid", testID[:len(testID)-1], testID + "-extra",
		"11111111111141118111111111111111", "gggggggg-1111-4111-8111-111111111111",
		"%20" + testID + "%20",
	} {
		t.Run(id, func(t *testing.T) {
			response := request(server, "PUT", "/api/companies/"+id, `{"name":"Updated Systems"}`, cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusBadRequest || len(result) != 1 ||
				result["error"] != "A company UUID is required" || store.companyUpdateCalls != 0 {
				t.Fatalf("invalid ID reached company update storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyUpdateCalls)
			}
		})
	}
}

func TestHandleUpdateCompanyRejectsInvalidInput(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, test := range []struct {
		name    string
		input   CompanyInput
		message string
	}{
		{name: "empty name", input: CompanyInput{}, message: "Company name must be between 1 and 200 characters"},
		{
			name: "whitespace name", input: CompanyInput{Name: " \t\n\u2003 "},
			message: "Company name must be between 1 and 200 characters",
		},
		{
			name: "invalid website", input: CompanyInput{Name: "Updated Systems", WebsiteURL: "/products"},
			message: "Website URL must be an absolute HTTP or HTTPS URL with a hostname and no embedded credentials",
		},
		{
			name: "email display name", input: CompanyInput{Name: "Updated Systems", ContactEmail: "Person <person@example.com>"},
			message: "Enter a valid contact email address without a display name",
		},
		{
			name: "sector exceeds character limit", input: CompanyInput{Name: "Updated Systems", Sector: strings.Repeat("é", 201)},
			message: "Sector must not exceed 200 characters",
		},
		{
			name: "summary exceeds byte limit", input: CompanyInput{Name: "Updated Systems", Summary: strings.Repeat("é", 5000) + "a"},
			message: "Summary must not exceed 10,000 bytes",
		},
		{
			name: "summary contains NUL", input: CompanyInput{Name: "Updated Systems", Summary: "Builds\x00software tools."},
			message: "Summary contains invalid text",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			body, err := json.Marshal(test.input)
			if err != nil {
				t.Fatal(err)
			}
			response := request(server, "PUT", "/api/companies/"+testID, string(body), cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusUnprocessableEntity || len(result) != 1 ||
				result["error"] != test.message || store.companyUpdateCalls != 0 {
				t.Fatalf("invalid company input reached update storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyUpdateCalls)
			}
		})
	}
}

func TestHandleUpdateCompanyRejectsMalformedRequest(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, test := range []struct {
		name        string
		body        string
		contentType string
		status      int
		message     string
	}{
		{
			name: "empty body", contentType: "application/json",
			status: http.StatusBadRequest, message: "Invalid request body",
		},
		{
			name: "invalid JSON", body: "{", contentType: "application/json",
			status: http.StatusBadRequest, message: "Invalid request body",
		},
		{
			name: "unknown field", body: `{"name":"Updated Systems","account_id":"other"}`, contentType: "application/json",
			status: http.StatusBadRequest, message: "Invalid request body",
		},
		{
			name: "wrong field type", body: `{"name":123}`, contentType: "application/json",
			status: http.StatusBadRequest, message: "Invalid request body",
		},
		{
			name: "multiple JSON objects", body: `{"name":"Updated Systems"} {}`, contentType: "application/json",
			status: http.StatusBadRequest, message: "Expected one JSON object",
		},
		{
			name: "oversized body", body: `{"name":"Updated Systems","summary":"` + strings.Repeat("x", 1<<20) + `"}`,
			contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body",
		},
		{
			name: "missing content type", body: `{"name":"Updated Systems"}`,
			status: http.StatusUnsupportedMediaType, message: "Send application/json",
		},
		{
			name: "wrong content type", body: `{"name":"Updated Systems"}`, contentType: "text/plain",
			status: http.StatusUnsupportedMediaType, message: "Send application/json",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("PUT", "http://localhost:8080/api/companies/"+testID, strings.NewReader(test.body))
			r.RemoteAddr = "127.0.0.1:12345"
			r.Header.Set("Origin", "http://localhost:8080")
			if test.contentType != "" {
				r.Header.Set("Content-Type", test.contentType)
			}
			r.Header.Set("X-CSRF-Token", csrf)
			r.AddCookie(cookie)
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, r)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 ||
				result["error"] != test.message || store.companyUpdateCalls != 0 {
				t.Fatalf("malformed company request reached update storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyUpdateCalls)
			}
		})
	}
}

func TestHandleUpdateCompanyRequiresActiveSession(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	expiredCookie := &http.Cookie{Name: cookie.Name, Value: "expired-company-update-session"}
	expired := server.sessions[cookie.Value]
	expired.Expires = time.Now().Add(-time.Minute)
	server.sessions[expiredCookie.Value] = expired
	for _, test := range []struct {
		name            string
		cookie          *http.Cookie
		requestDeletion bool
		status          int
		message         string
	}{
		{name: "missing session", status: http.StatusUnauthorized, message: "Sign in to continue"},
		{
			name: "unknown session", cookie: &http.Cookie{Name: cookie.Name, Value: "unknown"},
			status: http.StatusUnauthorized, message: "Sign in to continue",
		},
		{name: "expired session", cookie: expiredCookie, status: http.StatusUnauthorized, message: "Sign in to continue"},
		{name: "deleting account", cookie: cookie, requestDeletion: true, status: http.StatusNotFound, message: "Record not found"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.requestDeletion {
				if err := server.accounts.RequestDeletion(context.Background(), accountID); err != nil {
					t.Fatal(err)
				}
			}
			response := request(server, "PUT", "/api/companies/"+testID, `{"name":"Updated Systems"}`, test.cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 ||
				result["error"] != test.message || store.companyUpdateCalls != 0 {
				t.Fatalf("inactive session reached company update storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyUpdateCalls)
			}
		})
	}
}

func TestHandleUpdateCompanyRequiresCSRFAndOrigin(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, test := range []struct {
		name   string
		csrf   string
		origin string
	}{
		{name: "missing CSRF token", origin: "http://localhost:8080"},
		{name: "incorrect CSRF token", csrf: "incorrect", origin: "http://localhost:8080"},
		{name: "missing origin", csrf: csrf},
		{name: "incorrect origin", csrf: csrf, origin: "https://other.example"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("PUT", "http://localhost:8080/api/companies/"+testID, strings.NewReader(`{"name":"Updated Systems"}`))
			r.RemoteAddr = "127.0.0.1:12345"
			r.Header.Set("Content-Type", "application/json")
			if test.origin != "" {
				r.Header.Set("Origin", test.origin)
			}
			if test.csrf != "" {
				r.Header.Set("X-CSRF-Token", test.csrf)
			}
			r.AddCookie(cookie)
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, r)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusForbidden || len(result) != 1 ||
				result["error"] != "Session validation failed. Refresh and try again." || store.companyUpdateCalls != 0 {
				t.Fatalf("invalid CSRF token or origin reached company update storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyUpdateCalls)
			}
		})
	}
}

func TestHandleUpdateCompanyHandlesStoreErrors(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	store.company = Company{CompanyID: testID, Name: "Private company details"}
	for _, test := range []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{name: "not found", err: pgx.ErrNoRows, status: http.StatusNotFound, message: "Record not found"},
		{
			name: "wrapped not found", err: fmt.Errorf("private update details: %w", pgx.ErrNoRows),
			status: http.StatusNotFound, message: "Record not found",
		},
		{
			name: "database failure", err: errors.New("private database details"),
			status: http.StatusServiceUnavailable, message: "Database operation failed. Please try again.",
		},
		{
			name: "timeout", err: context.DeadlineExceeded,
			status: http.StatusServiceUnavailable, message: "Database operation failed. Please try again.",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store.err = test.err
			calls := store.companyUpdateCalls
			response := request(server, "PUT", "/api/companies/"+testID, `{"name":" Updated Systems "}`, cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 || result["error"] != test.message {
				t.Fatalf("unexpected company update error response: %d %s", response.Code, response.Body.String())
			}
			if store.companyUpdateCalls != calls+1 || store.companyUpdateID != testID ||
				store.companyUpdateAccountID != accountID || store.companyUpdateInput != (CompanyInput{Name: "Updated Systems"}) {
				t.Fatalf("wrong storage request: id=%s input=%+v account=%s calls=%d", store.companyUpdateID, store.companyUpdateInput, store.companyUpdateAccountID, store.companyUpdateCalls)
			}
		})
	}
}

func TestHandleDeleteCompany(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	for _, test := range []struct {
		name  string
		id    string
		query string
	}{
		{name: "delete without body", id: testID},
		{
			name: "account parameter cannot change owner", id: "22222222-2222-4222-8222-222222222222",
			query: "?account_id=" + testID,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("DELETE", "http://localhost:8080/api/companies/"+test.id+test.query, nil)
			r.RemoteAddr = "127.0.0.1:12345"
			r.Header.Set("Origin", "http://localhost:8080")
			r.Header.Set("X-CSRF-Token", csrf)
			r.AddCookie(cookie)
			calls := store.companyDeleteCalls
			before := time.Now()
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, r)
			after := time.Now()
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusOK || len(result) != 1 || result["status"] != "deleted" {
				t.Fatalf("delete company: %d %s", response.Code, response.Body.String())
			}
			if store.companyDeleteCalls != calls+1 || store.companyDeleteID != test.id || store.companyDeleteAccountID != accountID {
				t.Fatalf("wrong storage request: id=%s account=%s calls=%d", store.companyDeleteID, store.companyDeleteAccountID, store.companyDeleteCalls)
			}
			if store.companyDeleteDeadline.Before(before.Add(5*time.Second)) || store.companyDeleteDeadline.After(after.Add(5*time.Second)) {
				t.Fatal("storage did not receive a five-second deadline")
			}
		})
	}
}

func TestHandleDeleteCompanyRejectsInvalidID(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, id := range []string{
		"not-a-uuid", testID[:len(testID)-1], testID + "-extra",
		"11111111111141118111111111111111", "gggggggg-1111-4111-8111-111111111111",
		"%20" + testID + "%20",
	} {
		t.Run(id, func(t *testing.T) {
			response := request(server, "DELETE", "/api/companies/"+id, "", cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusBadRequest || len(result) != 1 ||
				result["error"] != "A company UUID is required" || store.companyDeleteCalls != 0 {
				t.Fatalf("invalid ID reached company deletion storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyDeleteCalls)
			}
		})
	}
}

func TestHandleDeleteCompanyRequiresActiveSession(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	expiredCookie := &http.Cookie{Name: cookie.Name, Value: "expired-company-delete-session"}
	expired := server.sessions[cookie.Value]
	expired.Expires = time.Now().Add(-time.Minute)
	server.sessions[expiredCookie.Value] = expired
	for _, test := range []struct {
		name            string
		cookie          *http.Cookie
		requestDeletion bool
		status          int
		message         string
	}{
		{name: "missing session", status: http.StatusUnauthorized, message: "Sign in to continue"},
		{
			name: "unknown session", cookie: &http.Cookie{Name: cookie.Name, Value: "unknown"},
			status: http.StatusUnauthorized, message: "Sign in to continue",
		},
		{name: "expired session", cookie: expiredCookie, status: http.StatusUnauthorized, message: "Sign in to continue"},
		{name: "deleting account", cookie: cookie, requestDeletion: true, status: http.StatusNotFound, message: "Record not found"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.requestDeletion {
				if err := server.accounts.RequestDeletion(context.Background(), accountID); err != nil {
					t.Fatal(err)
				}
			}
			response := request(server, "DELETE", "/api/companies/"+testID, "", test.cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 ||
				result["error"] != test.message || store.companyDeleteCalls != 0 {
				t.Fatalf("inactive session reached company deletion storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyDeleteCalls)
			}
		})
	}
}

func TestHandleDeleteCompanyRequiresCSRFAndOrigin(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, test := range []struct {
		name   string
		csrf   string
		origin string
	}{
		{name: "missing CSRF token", origin: "http://localhost:8080"},
		{name: "incorrect CSRF token", csrf: "incorrect", origin: "http://localhost:8080"},
		{name: "missing origin", csrf: csrf},
		{name: "incorrect origin", csrf: csrf, origin: "https://other.example"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("DELETE", "http://localhost:8080/api/companies/"+testID, nil)
			r.RemoteAddr = "127.0.0.1:12345"
			if test.origin != "" {
				r.Header.Set("Origin", test.origin)
			}
			if test.csrf != "" {
				r.Header.Set("X-CSRF-Token", test.csrf)
			}
			r.AddCookie(cookie)
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, r)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusForbidden || len(result) != 1 ||
				result["error"] != "Session validation failed. Refresh and try again." || store.companyDeleteCalls != 0 {
				t.Fatalf("invalid CSRF token or origin reached company deletion storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyDeleteCalls)
			}
		})
	}
}

func TestHandleDeleteCompanyHandlesStoreErrors(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	for _, test := range []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{name: "not found", err: pgx.ErrNoRows, status: http.StatusNotFound, message: "Record not found"},
		{
			name: "wrapped not found", err: fmt.Errorf("private deletion details: %w", pgx.ErrNoRows),
			status: http.StatusNotFound, message: "Record not found",
		},
		{
			name: "database failure", err: errors.New("private database details"),
			status: http.StatusServiceUnavailable, message: "Database operation failed. Please try again.",
		},
		{
			name: "timeout", err: context.DeadlineExceeded,
			status: http.StatusServiceUnavailable, message: "Database operation failed. Please try again.",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store.err = test.err
			calls := store.companyDeleteCalls
			response := request(server, "DELETE", "/api/companies/"+testID, "", cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 || result["error"] != test.message {
				t.Fatalf("unexpected company deletion error response: %d %s", response.Code, response.Body.String())
			}
			if store.companyDeleteCalls != calls+1 || store.companyDeleteID != testID || store.companyDeleteAccountID != accountID {
				t.Fatalf("wrong storage request: id=%s account=%s calls=%d", store.companyDeleteID, store.companyDeleteAccountID, store.companyDeleteCalls)
			}
		})
	}
}

func TestValidateCompanyInput(t *testing.T) {
	longEmail := strings.Repeat("a", 64) + "@" + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 61)
	for _, test := range []struct {
		name    string
		input   CompanyInput
		message string
	}{
		{
			name:  "minimum name length",
			input: CompanyInput{Name: "é"},
		},
		{
			name:  "name at character limit",
			input: CompanyInput{Name: strings.Repeat("é", 200)},
		},
		{
			name: "website at byte limit",
			input: CompanyInput{
				Name: "Example Systems", WebsiteURL: "https://example.com/" + strings.Repeat("a", 2048-len("https://example.com/")),
			},
		},
		{
			name:  "email at byte limit",
			input: CompanyInput{Name: "Example Systems", ContactEmail: longEmail},
		},
		{
			name:  "sector at character limit",
			input: CompanyInput{Name: "Example Systems", Sector: strings.Repeat("é", 200)},
		},
		{
			name:  "summary at byte limit",
			input: CompanyInput{Name: "Example Systems", Summary: strings.Repeat("é", 5000)},
		},
		{
			name:  "HTTP website",
			input: CompanyInput{Name: "Example Systems", WebsiteURL: "http://example.com/products"},
		},
		{
			name:  "uppercase HTTPS scheme",
			input: CompanyInput{Name: "Example Systems", WebsiteURL: "HTTPS://example.com/products"},
		},
		{
			name:    "malformed website",
			input:   CompanyInput{Name: "Example Systems", WebsiteURL: "https://example.com/%zz"},
			message: "Website URL must be an absolute HTTP or HTTPS URL with a hostname and no embedded credentials",
		},
		{
			name:    "website without hostname",
			input:   CompanyInput{Name: "Example Systems", WebsiteURL: "https:///products"},
			message: "Website URL must be an absolute HTTP or HTTPS URL with a hostname and no embedded credentials",
		},
		{
			name:    "email exceeds byte limit",
			input:   CompanyInput{Name: "Example Systems", ContactEmail: longEmail + "d"},
			message: "Enter a valid contact email address without a display name",
		},
		{
			name:    "invalid UTF-8 name",
			input:   CompanyInput{Name: "Example\xffSystems"},
			message: "Company name contains invalid text",
		},
		{
			name:    "invalid UTF-8 website",
			input:   CompanyInput{Name: "Example Systems", WebsiteURL: "https://example.com/\xffproducts"},
			message: "Website URL contains invalid text",
		},
		{
			name:    "invalid UTF-8 email",
			input:   CompanyInput{Name: "Example Systems", ContactEmail: "person\xff@example.com"},
			message: "Contact email contains invalid text",
		},
		{
			name:    "invalid UTF-8 sector",
			input:   CompanyInput{Name: "Example Systems", Sector: "Software\xfftools"},
			message: "Sector contains invalid text",
		},
		{
			name:    "invalid UTF-8 summary",
			input:   CompanyInput{Name: "Example Systems", Summary: "Builds\xffsoftware tools."},
			message: "Summary contains invalid text",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := validateCompanyInput(test.input)
			if test.message != "" {
				if err == nil || err.Error() != test.message || got != (CompanyInput{}) {
					t.Fatalf("invalid company input returned %+v, %v; want empty input and %q", got, err, test.message)
				}
				return
			}
			if err != nil {
				t.Fatalf("valid company input rejected: %v", err)
			}
			if got != test.input {
				t.Fatalf("validated input = %+v, want %+v", got, test.input)
			}
		})
	}
}

func TestHandleCompanyRejectsInvalidID(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	for _, id := range []string{
		"not-a-uuid", testID[:len(testID)-1], testID + "-extra",
		"11111111111141118111111111111111", "gggggggg-1111-4111-8111-111111111111",
		"%20" + testID + "%20",
	} {
		t.Run(id, func(t *testing.T) {
			response := request(server, "GET", "/api/companies/"+id, "", cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusBadRequest || len(result) != 1 ||
				result["error"] != "A company UUID is required" || store.companyLookupCalls != 0 {
				t.Fatalf("invalid ID reached storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyLookupCalls)
			}
		})
	}
}

func TestHandleCompanyRequiresActiveSession(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	expiredCookie := &http.Cookie{Name: "sefir_session", Value: "expired-company-lookup-session"}
	expired := server.sessions[cookie.Value]
	expired.Expires = time.Now().Add(-time.Minute)
	server.sessions[expiredCookie.Value] = expired
	for _, test := range []struct {
		name            string
		cookie          *http.Cookie
		requestDeletion bool
		status          int
		message         string
	}{
		{name: "missing session", status: http.StatusUnauthorized, message: "Sign in to continue"},
		{
			name: "unknown session", cookie: &http.Cookie{Name: "sefir_session", Value: "unknown"},
			status: http.StatusUnauthorized, message: "Sign in to continue",
		},
		{name: "expired session", cookie: expiredCookie, status: http.StatusUnauthorized, message: "Sign in to continue"},
		{name: "deleting account", cookie: cookie, requestDeletion: true, status: http.StatusNotFound, message: "Record not found"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.requestDeletion {
				if err := server.accounts.RequestDeletion(context.Background(), accountID); err != nil {
					t.Fatal(err)
				}
			}
			response := request(server, "GET", "/api/companies/"+testID, "", test.cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 ||
				result["error"] != test.message || store.companyLookupCalls != 0 {
				t.Fatalf("inactive session reached company storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.companyLookupCalls)
			}
		})
	}
}

func TestHandleCompanyHandlesStoreErrors(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	store.company = Company{CompanyID: testID, Name: "Private company details"}
	for _, test := range []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{name: "not found", err: pgx.ErrNoRows, status: http.StatusNotFound, message: "Record not found"},
		{
			name: "database failure", err: errors.New("private database details"),
			status: http.StatusServiceUnavailable, message: "Database operation failed. Please try again.",
		},
		{
			name: "timeout", err: context.DeadlineExceeded,
			status: http.StatusServiceUnavailable, message: "Database operation failed. Please try again.",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store.err = test.err
			calls := store.companyLookupCalls
			response := request(server, "GET", "/api/companies/"+testID, "", cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 || result["error"] != test.message {
				t.Fatalf("unexpected lookup error response: %d %s", response.Code, response.Body.String())
			}
			if store.companyLookupCalls != calls+1 || store.companyLookupID != testID || store.companyLookupAccountID != accountID {
				t.Fatalf("wrong storage request: id=%s account=%s calls=%d", store.companyLookupID, store.companyLookupAccountID, store.companyLookupCalls)
			}
		})
	}
}
