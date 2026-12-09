package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestHandleDeleteCompanyResearchFinding(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	for _, test := range []struct {
		name      string
		companyID string
		findingID string
		query     string
	}{
		{name: "delete without body or content type", companyID: testID, findingID: "22222222-2222-4222-8222-222222222222"},
		{
			name:      "query parameters cannot change owner or IDs",
			companyID: "33333333-3333-4333-8333-333333333333", findingID: "44444444-4444-4444-8444-444444444444",
			query: "?account_id=" + testID + "&company_id=" + testID + "&finding_id=22222222-2222-4222-8222-222222222222",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("DELETE", "http://localhost:8080/api/companies/"+test.companyID+"/research/findings/"+test.findingID+test.query, nil)
			r.RemoteAddr = "127.0.0.1:12345"
			r.Header.Set("Origin", "http://localhost:8080")
			r.Header.Set("X-CSRF-Token", csrf)
			r.AddCookie(cookie)
			calls := store.researchDeleteCalls
			before := time.Now()
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, r)
			after := time.Now()
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" ||
				len(result) != 1 || result["status"] != "deleted" {
				t.Fatalf("delete company research finding: %d %s", response.Code, response.Body.String())
			}
			if store.researchDeleteCalls != calls+1 || store.researchDeleteCompanyID != test.companyID ||
				store.researchDeleteFindingID != test.findingID || store.researchDeleteAccountID != accountID {
				t.Fatalf("wrong storage request: company=%s finding=%s account=%s calls=%d",
					store.researchDeleteCompanyID, store.researchDeleteFindingID, store.researchDeleteAccountID, store.researchDeleteCalls)
			}
			if store.researchDeleteDeadline.Before(before.Add(5*time.Second)) || store.researchDeleteDeadline.After(after.Add(5*time.Second)) {
				t.Fatal("storage did not receive a five-second deadline")
			}
			if store.companyDeleteCalls != 0 {
				t.Fatal("finding deletion also requested company deletion")
			}
		})
	}
}

func TestHandleDeleteCompanyResearchFindingRejectsInvalidIDs(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, id := range []string{
		"not-a-uuid", testID[:len(testID)-1], testID + "-extra",
		"11111111111141118111111111111111", "gggggggg-1111-4111-8111-111111111111",
		"%20" + testID + "%20", testID + "%00",
	} {
		for _, test := range []struct {
			name      string
			companyID string
			findingID string
			message   string
		}{
			{name: "company ID", companyID: id, findingID: testID, message: "A company UUID is required"},
			{name: "finding ID", companyID: testID, findingID: id, message: "A finding UUID is required"},
		} {
			t.Run(test.name+"/"+id, func(t *testing.T) {
				response := request(server, "DELETE", "/api/companies/"+test.companyID+"/research/findings/"+test.findingID, "", cookie, csrf)
				var result map[string]string
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if response.Code != http.StatusBadRequest || len(result) != 1 || result["error"] != test.message || store.researchDeleteCalls != 0 {
					t.Fatalf("invalid ID reached storage or returned the wrong error: %d %s; store calls: %d",
						response.Code, response.Body.String(), store.researchDeleteCalls)
				}
			})
		}
	}
}

func TestHandleDeleteCompanyResearchFindingRequiresActiveSession(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	expiredCookie := &http.Cookie{Name: cookie.Name, Value: "expired-research-delete-session"}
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
			response := request(server, "DELETE", "/api/companies/"+testID+"/research/findings/22222222-2222-4222-8222-222222222222", "", test.cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 || result["error"] != test.message || store.researchDeleteCalls != 0 {
				t.Fatalf("inactive session reached storage or returned the wrong error: %d %s; store calls: %d",
					response.Code, response.Body.String(), store.researchDeleteCalls)
			}
		})
	}
}

func TestHandleDeleteCompanyResearchFindingRequiresCSRFAndOrigin(t *testing.T) {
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
			r := httptest.NewRequest("DELETE", "http://localhost:8080/api/companies/"+testID+"/research/findings/22222222-2222-4222-8222-222222222222", nil)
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
				result["error"] != "Session validation failed. Refresh and try again." || store.researchDeleteCalls != 0 {
				t.Fatalf("invalid CSRF token or origin reached storage or returned the wrong error: %d %s; store calls: %d",
					response.Code, response.Body.String(), store.researchDeleteCalls)
			}
		})
	}
}

func TestHandleDeleteCompanyResearchFindingHandlesStoreErrors(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	findingID := "22222222-2222-4222-8222-222222222222"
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
			calls := store.researchDeleteCalls
			response := request(server, "DELETE", "/api/companies/"+testID+"/research/findings/"+findingID, "", cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 || result["error"] != test.message {
				t.Fatalf("unexpected research deletion error response: %d %s", response.Code, response.Body.String())
			}
			if store.researchDeleteCalls != calls+1 || store.researchDeleteCompanyID != testID ||
				store.researchDeleteFindingID != findingID || store.researchDeleteAccountID != accountID {
				t.Fatalf("wrong storage request: company=%s finding=%s account=%s calls=%d",
					store.researchDeleteCompanyID, store.researchDeleteFindingID, store.researchDeleteAccountID, store.researchDeleteCalls)
			}
		})
	}
}
