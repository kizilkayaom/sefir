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

func TestHandleCompanyResearchFindings(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	companyID := testID
	created := time.Date(2026, 12, 8, 12, 0, 0, 123456000, time.UTC)
	fields := []string{"sector", "product", "summary", "contact_email"}
	findings := make([]SavedCompanyResearchFinding, 101)
	for i := range findings {
		finding := SavedCompanyResearchFinding{
			FindingID:   fmt.Sprintf("%08x-0000-4000-8000-000000000001", len(findings)-i),
			CompanyID:   companyID,
			Field:       fields[i%len(fields)],
			Value:       fmt.Sprintf("  İstanbul tools %d  ", i+1),
			SourceURL:   fmt.Sprintf("https://company.example/products?id=%d&lang=tr", i+1),
			Evidence:    fmt.Sprintf("\tWe build \"tools\" in İstanbul.\nFinding %d.\n", i+1),
			RetrievedAt: created.Add(-24*time.Hour + time.Duration(i)*time.Minute),
			CreatedAt:   created.Add(-time.Duration(i) * time.Hour),
		}
		if finding.Field == "contact_email" {
			finding.Value = fmt.Sprintf("contact-%d@example.com", i+1)
			finding.Evidence = "Email " + finding.Value + " for details."
		}
		findings[i] = finding
	}
	for _, test := range []struct {
		name    string
		query   string
		items   []SavedCompanyResearchFinding
		limit   int
		offset  int
		count   int
		hasMore bool
	}{
		{name: "defaults", items: findings[:4], limit: 25, count: 4},
		{name: "minimum limit", query: "?limit=1", items: findings[:2], limit: 1, count: 1, hasMore: true},
		{name: "next page exists", query: "?limit=2&offset=10", items: findings[10:13], limit: 2, offset: 10, count: 2, hasMore: true},
		{name: "last page", query: "?limit=2&offset=100", items: findings[100:], limit: 2, offset: 100, count: 1},
		{name: "exact limit", query: "?limit=2", items: findings[:2], limit: 2, count: 2},
		{name: "empty page", query: "?limit=2&offset=101", limit: 2, offset: 101},
		{name: "empty slice", items: []SavedCompanyResearchFinding{}, limit: 25},
		{name: "maximum limit", query: "?limit=100", items: findings, limit: 100, count: 100, hasMore: true},
		{name: "maximum offset", query: "?offset=1000000", limit: 25, offset: 1000000},
		{
			name:  "query parameters cannot change owner or company",
			query: "?account_id=22222222-2222-4222-8222-222222222222&company_id=33333333-3333-4333-8333-333333333333",
			items: findings[:1], limit: 25, count: 1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store.companyFindings = test.items
			calls := store.companyFindingsCalls
			before := time.Now()
			response := request(server, "GET", "/api/companies/"+companyID+"/research/findings"+test.query, "", cookie, "")
			if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("list company research findings: %d %s", response.Code, response.Body.String())
			}
			var result struct {
				Items      []SavedCompanyResearchFinding `json:"items"`
				HasMore    bool                          `json:"has_more"`
				Offset     int                           `json:"offset"`
				NextOffset int                           `json:"next_offset"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Items == nil || len(result.Items) != test.count || result.HasMore != test.hasMore ||
				result.Offset != test.offset || result.NextOffset != test.offset+test.count {
				t.Fatalf("unexpected findings page: %s", response.Body.String())
			}
			for i, got := range result.Items {
				want := test.items[i]
				if got.FindingID != want.FindingID || got.CompanyID != want.CompanyID || got.Field != want.Field ||
					got.Value != want.Value || got.SourceURL != want.SourceURL || got.Evidence != want.Evidence ||
					!got.RetrievedAt.Equal(want.RetrievedAt) || !got.CreatedAt.Equal(want.CreatedAt) {
					t.Fatalf("finding %d fields or order changed: got=%+v want=%+v", i, got, want)
				}
			}
			if store.companyFindingsCalls != calls+1 || store.companyFindingsID != companyID ||
				store.companyFindingsAccountID != accountID || store.limit != test.limit+1 || store.offset != test.offset {
				t.Fatalf("wrong storage request: company=%s account=%s limit=%d offset=%d calls=%d",
					store.companyFindingsID, store.companyFindingsAccountID, store.limit, store.offset, store.companyFindingsCalls)
			}
			if store.companyFindingsDeadline.Before(before.Add(5*time.Second)) ||
				store.companyFindingsDeadline.After(time.Now().Add(5*time.Second)) {
				t.Fatal("storage did not receive a five-second deadline")
			}
		})
	}
}

func TestHandleCompanyResearchFindingsRejectsInvalidID(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	for _, id := range []string{
		"not-a-uuid", testID[:len(testID)-1], testID + "-extra",
		"11111111111141118111111111111111", "gggggggg-1111-4111-8111-111111111111",
		"%20" + testID + "%20", testID + "%00",
	} {
		t.Run(id, func(t *testing.T) {
			response := request(server, "GET", "/api/companies/"+id+"/research/findings", "", cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusBadRequest || len(result) != 1 ||
				result["error"] != "A company UUID is required" || store.companyFindingsCalls != 0 {
				t.Fatalf("invalid ID reached storage or returned the wrong error: %d %s; store calls: %d",
					response.Code, response.Body.String(), store.companyFindingsCalls)
			}
		})
	}
}

func TestHandleCompanyResearchFindingsRejectsInvalidPagination(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	for _, query := range []string{
		"limit=0", "limit=-1", "limit=101", "limit=invalid", "limit=1.5",
		"limit=999999999999999999999", "offset=-1", "offset=1000001", "offset=invalid",
		"offset=1.5", "offset=999999999999999999999",
	} {
		t.Run(query, func(t *testing.T) {
			response := request(server, "GET", "/api/companies/"+testID+"/research/findings?"+query, "", cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusBadRequest || len(result) != 1 ||
				result["error"] != "Invalid pagination" || store.companyFindingsCalls != 0 {
				t.Fatalf("invalid pagination reached storage or returned the wrong error: %d %s; store calls: %d",
					response.Code, response.Body.String(), store.companyFindingsCalls)
			}
		})
	}
}

func TestHandleCompanyResearchFindingsRequiresActiveSession(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	expiredCookie := &http.Cookie{Name: "sefir_session", Value: "expired-company-findings-session"}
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
			response := request(server, "GET", "/api/companies/"+testID+"/research/findings", "", test.cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 ||
				result["error"] != test.message || store.companyFindingsCalls != 0 {
				t.Fatalf("inactive session reached storage or returned the wrong error: %d %s; store calls: %d",
					response.Code, response.Body.String(), store.companyFindingsCalls)
			}
		})
	}
}

func TestHandleCompanyResearchFindingsHandlesStoreErrors(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	store.companyFindings = []SavedCompanyResearchFinding{{
		FindingID: testID, CompanyID: testID, Field: "summary", Value: "Private company details",
		SourceURL: "https://private.example/research", Evidence: "Private research evidence",
		RetrievedAt: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC),
		CreatedAt:   time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC),
	}}
	for _, test := range []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{name: "not found", err: pgx.ErrNoRows, status: http.StatusNotFound, message: "Record not found"},
		{
			name: "wrapped not found", err: fmt.Errorf("private lookup details: %w", pgx.ErrNoRows),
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
			calls := store.companyFindingsCalls
			response := request(server, "GET", "/api/companies/"+testID+"/research/findings?limit=2&offset=3", "", cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 || result["error"] != test.message {
				t.Fatalf("unexpected company research findings error response: %d %s", response.Code, response.Body.String())
			}
			if store.companyFindingsCalls != calls+1 || store.companyFindingsID != testID ||
				store.companyFindingsAccountID != accountID || store.limit != 3 || store.offset != 3 {
				t.Fatalf("wrong storage request: company=%s account=%s limit=%d offset=%d calls=%d",
					store.companyFindingsID, store.companyFindingsAccountID, store.limit, store.offset, store.companyFindingsCalls)
			}
		})
	}
}
