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

func TestHandleCompanyContacts(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	companyID := testID
	created := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	contacts := make([]Contact, 101)
	for i := range contacts {
		contact := Contact{
			ID:        fmt.Sprintf("%08x-0000-4000-8000-000000000001", i+1),
			CompanyID: &companyID,
			Status:    "confirmed",
			CreatedAt: created.Add(-time.Duration(i) * time.Hour),
		}
		if i == 1 {
			contact.Status = "proposed"
		} else {
			name := fmt.Sprintf("Contact %d", i+1)
			email := fmt.Sprintf("contact-%d@example.com", i+1)
			organization := fmt.Sprintf("Organization %d", i+1)
			role := fmt.Sprintf("Role %d", i+1)
			context := fmt.Sprintf("Fictional résumé discussion.\nContact %d.", i+1)
			contact.Name = &name
			contact.Email = &email
			contact.Organization = &organization
			contact.Role = &role
			contact.Context = &context
		}
		contacts[i] = contact
	}
	for _, test := range []struct {
		name    string
		query   string
		items   []Contact
		limit   int
		offset  int
		count   int
		hasMore bool
	}{
		{name: "defaults", items: contacts[:2], limit: 25, count: 2},
		{name: "minimum limit", query: "?limit=1", items: contacts[:2], limit: 1, count: 1, hasMore: true},
		{name: "next page exists", query: "?limit=2&offset=10", items: contacts[:3], limit: 2, offset: 10, count: 2, hasMore: true},
		{name: "last page", query: "?limit=2&offset=2", items: contacts[2:3], limit: 2, offset: 2, count: 1},
		{name: "exact limit", query: "?limit=2", items: contacts[:2], limit: 2, count: 2},
		{name: "empty page", query: "?limit=2&offset=3", limit: 2, offset: 3},
		{name: "empty slice", items: []Contact{}, limit: 25},
		{name: "maximum limit", query: "?limit=100", items: contacts, limit: 100, count: 100, hasMore: true},
		{name: "maximum offset", query: "?offset=1000000", limit: 25, offset: 1000000},
		{
			name:  "query parameters cannot change owner or company",
			query: "?account_id=22222222-2222-4222-8222-222222222222&company_id=33333333-3333-4333-8333-333333333333",
			items: contacts[:1], limit: 25, count: 1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store.companyContacts = test.items
			calls := store.companyContactsCalls
			before := time.Now()
			response := request(server, "GET", "/api/companies/"+companyID+"/contacts"+test.query, "", cookie, "")
			if response.Code != http.StatusOK {
				t.Fatalf("list company contacts: %d %s", response.Code, response.Body.String())
			}
			var result struct {
				Items      []Contact `json:"items"`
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
				if got.ID != want.ID || got.Status != want.Status || !got.CreatedAt.Equal(want.CreatedAt) {
					t.Fatalf("contact %d metadata or order changed: %+v, want %+v", i, got, want)
				}
				for _, field := range []struct {
					name string
					got  *string
					want *string
				}{
					{name: "name", got: got.Name, want: want.Name},
					{name: "email", got: got.Email, want: want.Email},
					{name: "organization", got: got.Organization, want: want.Organization},
					{name: "company ID", got: got.CompanyID, want: want.CompanyID},
					{name: "role", got: got.Role, want: want.Role},
					{name: "context", got: got.Context, want: want.Context},
				} {
					if field.want == nil {
						if field.got != nil {
							t.Fatalf("contact %d %s should be null, got %q", i, field.name, *field.got)
						}
					} else if field.got == nil || *field.got != *field.want {
						t.Fatalf("contact %d %s differs from expected %q", i, field.name, *field.want)
					}
				}
			}
			if store.companyContactsCalls != calls+1 || store.companyContactsID != companyID ||
				store.companyContactsAccountID != accountID || store.limit != test.limit+1 || store.offset != test.offset {
				t.Fatalf("wrong storage request: company=%s account=%s limit=%d offset=%d calls=%d",
					store.companyContactsID, store.companyContactsAccountID, store.limit, store.offset, store.companyContactsCalls)
			}
			if store.companyContactsDeadline.Before(before.Add(5*time.Second)) ||
				store.companyContactsDeadline.After(time.Now().Add(5*time.Second)) {
				t.Fatal("storage did not receive a five-second deadline")
			}
		})
	}
}

func TestHandleCompanyContactsRejectsInvalidID(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	for _, id := range []string{
		"not-a-uuid", testID[:len(testID)-1], testID + "-extra",
		"11111111111141118111111111111111", "gggggggg-1111-4111-8111-111111111111",
		"%20" + testID + "%20",
	} {
		t.Run(id, func(t *testing.T) {
			response := request(server, "GET", "/api/companies/"+id+"/contacts", "", cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusBadRequest || len(result) != 1 ||
				result["error"] != "A company UUID is required" || store.companyContactsCalls != 0 {
				t.Fatalf("invalid ID reached storage or returned the wrong error: %d %s; store calls: %d",
					response.Code, response.Body.String(), store.companyContactsCalls)
			}
		})
	}
}

func TestHandleCompanyContactsRejectsInvalidPagination(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	for _, query := range []string{
		"limit=0", "limit=-1", "limit=101", "limit=invalid", "limit=1.5",
		"limit=999999999999999999999", "offset=-1", "offset=1000001", "offset=invalid",
		"offset=1.5", "offset=999999999999999999999",
	} {
		t.Run(query, func(t *testing.T) {
			response := request(server, "GET", "/api/companies/"+testID+"/contacts?"+query, "", cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusBadRequest || len(result) != 1 ||
				result["error"] != "Invalid pagination" || store.companyContactsCalls != 0 {
				t.Fatalf("invalid pagination reached storage or returned the wrong error: %d %s; store calls: %d",
					response.Code, response.Body.String(), store.companyContactsCalls)
			}
		})
	}
}

func TestHandleCompanyContactsRequiresActiveSession(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	expiredCookie := &http.Cookie{Name: "sefir_session", Value: "expired-company-contacts-session"}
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
			response := request(server, "GET", "/api/companies/"+testID+"/contacts", "", test.cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 ||
				result["error"] != test.message || store.companyContactsCalls != 0 {
				t.Fatalf("inactive session reached storage or returned the wrong error: %d %s; store calls: %d",
					response.Code, response.Body.String(), store.companyContactsCalls)
			}
		})
	}
}

func TestHandleCompanyContactsHandlesStoreErrors(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, _ := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	name, email := "Private contact details", "private@example.com"
	store.companyContacts = []Contact{{ID: testID, Name: &name, Email: &email, Status: "confirmed"}}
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
			calls := store.companyContactsCalls
			response := request(server, "GET", "/api/companies/"+testID+"/contacts?limit=2&offset=3", "", cookie, "")
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 || result["error"] != test.message {
				t.Fatalf("unexpected company contacts error response: %d %s", response.Code, response.Body.String())
			}
			if store.companyContactsCalls != calls+1 || store.companyContactsID != testID ||
				store.companyContactsAccountID != accountID || store.limit != 3 || store.offset != 3 {
				t.Fatalf("wrong storage request: company=%s account=%s limit=%d offset=%d calls=%d",
					store.companyContactsID, store.companyContactsAccountID, store.limit, store.offset, store.companyContactsCalls)
			}
		})
	}
}
