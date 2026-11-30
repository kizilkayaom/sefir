package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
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
