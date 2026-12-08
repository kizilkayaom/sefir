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

func TestHandleSaveCompanyResearch(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	retrieved := time.Date(2026, 12, 8, 12, 30, 45, 123456000, time.FixedZone("UTC+3", 3*60*60))
	created := retrieved.Add(time.Hour)
	fields := []string{"sector", "product", "summary", "contact_email"}
	findings := make([]CompanyResearchFinding, 20)
	saved := make([]SavedCompanyResearchFinding, len(findings))
	for i := range findings {
		finding := CompanyResearchFinding{
			Field:     fields[i%len(fields)],
			Value:     fmt.Sprintf("  İstanbul tools %d  ", i+1),
			SourceURL: fmt.Sprintf("https://company.example/products?id=%d&lang=tr", i+1),
			Evidence:  fmt.Sprintf("\tWe build \"tools\" in İstanbul.\nFinding %d.\n", i+1),
		}
		if finding.Field == "contact_email" {
			finding.Value = fmt.Sprintf("contact-%d@example.com", i+1)
			finding.Evidence = "Email " + finding.Value + " for details."
		}
		findings[i] = finding
		saved[i] = SavedCompanyResearchFinding{
			FindingID: fmt.Sprintf("%08x-0000-4000-8000-000000000001", len(findings)-i),
			CompanyID: testID, Field: finding.Field, Value: finding.Value,
			SourceURL: finding.SourceURL, Evidence: finding.Evidence,
			RetrievedAt: retrieved.UTC(), CreatedAt: created.Add(time.Duration(i) * time.Minute).UTC(),
		}
	}
	for _, test := range []struct {
		name  string
		count int
		query string
	}{
		{name: "one finding", count: 1},
		{name: "maximum batch", count: 20},
		{
			name: "query parameters cannot change owner or company", count: 1,
			query: "?account_id=22222222-2222-4222-8222-222222222222&company_id=33333333-3333-4333-8333-333333333333",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := SaveCompanyResearchInput{RetrievedAt: retrieved, Findings: findings[:test.count]}
			body, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			store.savedCompanyResearch = saved[:test.count]
			calls := store.researchSaveCalls
			before := time.Now()
			response := request(server, "POST", "/api/companies/"+testID+"/research/findings"+test.query, string(body), cookie, csrf)
			after := time.Now()
			if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("save company research: %d %s", response.Code, response.Body.String())
			}
			var result struct {
				Items []SavedCompanyResearchFinding `json:"items"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Items) != test.count {
				t.Fatalf("saved findings count = %d, want %d", len(result.Items), test.count)
			}
			for i, got := range result.Items {
				want := saved[i]
				if got.FindingID != want.FindingID || got.CompanyID != want.CompanyID || got.Field != want.Field ||
					got.Value != want.Value || got.SourceURL != want.SourceURL || got.Evidence != want.Evidence ||
					!got.RetrievedAt.Equal(want.RetrievedAt) || !got.CreatedAt.Equal(want.CreatedAt) {
					t.Fatalf("saved finding %d changed: got=%+v want=%+v", i, got, want)
				}
			}
			if !store.researchSaveInput.RetrievedAt.Equal(input.RetrievedAt) || len(store.researchSaveInput.Findings) != test.count {
				t.Fatalf("storage received different research input: %+v", store.researchSaveInput)
			}
			for i, got := range store.researchSaveInput.Findings {
				if got != input.Findings[i] {
					t.Fatalf("storage finding %d changed: got=%+v want=%+v", i, got, input.Findings[i])
				}
			}
			if store.researchSaveCalls != calls+1 || store.researchSaveCompanyID != testID || store.researchSaveAccountID != accountID {
				t.Fatalf("wrong storage request: company=%s account=%s calls=%d", store.researchSaveCompanyID, store.researchSaveAccountID, store.researchSaveCalls)
			}
			if store.researchSaveDeadline.Before(before.Add(5*time.Second)) || store.researchSaveDeadline.After(after.Add(5*time.Second)) {
				t.Fatal("storage did not receive a five-second deadline")
			}
		})
	}
}

func TestHandleSaveCompanyResearchRejectsMalformedRequests(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	validBody := `{"retrieved_at":"2026-12-08T12:30:45Z","findings":[{"field":"product","value":"Tools","source_url":"https://company.example/","evidence":"We build tools."}]}`
	for _, id := range []string{
		"not-a-uuid", testID[:len(testID)-1], testID + "-extra",
		"11111111111141118111111111111111", "gggggggg-1111-4111-8111-111111111111",
		"%20" + testID + "%20", testID + "%00",
	} {
		t.Run("company ID/"+id, func(t *testing.T) {
			response := request(server, "POST", "/api/companies/"+id+"/research/findings", validBody, cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusBadRequest || len(result) != 1 ||
				result["error"] != "A company UUID is required" || store.researchSaveCalls != 0 {
				t.Fatalf("invalid ID reached storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.researchSaveCalls)
			}
		})
	}
	for _, test := range []struct {
		name        string
		body        string
		contentType string
		status      int
		message     string
	}{
		{name: "empty body", contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body"},
		{name: "invalid JSON", body: "{", contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body"},
		{name: "null", body: "null", contentType: "application/json", status: http.StatusBadRequest, message: "Expected one JSON object"},
		{name: "array", body: "[]", contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body"},
		{name: "scalar", body: `"research"`, contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body"},
		{name: "invalid timestamp", body: `{"retrieved_at":"yesterday"}`, contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body"},
		{name: "wrong timestamp type", body: `{"retrieved_at":123}`, contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body"},
		{name: "wrong findings type", body: `{"findings":{}}`, contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body"},
		{name: "wrong finding type", body: `{"findings":[123]}`, contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body"},
		{name: "wrong value type", body: `{"findings":[{"value":123}]}`, contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body"},
		{
			name: "account override", body: strings.TrimSuffix(validBody, "}") + `,"account_id":"22222222-2222-4222-8222-222222222222"}`,
			contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body",
		},
		{
			name: "company override", body: strings.TrimSuffix(validBody, "}") + `,"company_id":"22222222-2222-4222-8222-222222222222"}`,
			contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body",
		},
		{
			name: "unknown finding field", body: strings.Replace(validBody, `"field":"product"`, `"field":"product","finding_id":"`+testID+`"`, 1),
			contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body",
		},
		{name: "multiple JSON objects", body: validBody + " {}", contentType: "application/json", status: http.StatusBadRequest, message: "Expected one JSON object"},
		{name: "trailing garbage", body: validBody + " trailing", contentType: "application/json", status: http.StatusBadRequest, message: "Expected one JSON object"},
		{
			name: "oversized body", body: strings.Replace(validBody, `"Tools"`, `"`+strings.Repeat("x", 1<<20)+`"`, 1),
			contentType: "application/json", status: http.StatusBadRequest, message: "Invalid request body",
		},
		{name: "missing content type", body: validBody, status: http.StatusUnsupportedMediaType, message: "Send application/json"},
		{name: "wrong content type", body: validBody, contentType: "text/plain", status: http.StatusUnsupportedMediaType, message: "Send application/json"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "http://localhost:8080/api/companies/"+testID+"/research/findings", strings.NewReader(test.body))
			r.RemoteAddr = "127.0.0.1:12345"
			r.Header.Set("Origin", "http://localhost:8080")
			r.Header.Set("X-CSRF-Token", csrf)
			if test.contentType != "" {
				r.Header.Set("Content-Type", test.contentType)
			}
			r.AddCookie(cookie)
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, r)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 || result["error"] != test.message || store.researchSaveCalls != 0 {
				t.Fatalf("malformed request reached storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.researchSaveCalls)
			}
		})
	}
}

func TestHandleSaveCompanyResearchRejectsInvalidInput(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, test := range []struct {
		name    string
		change  func(*SaveCompanyResearchInput)
		message string
	}{
		{
			name: "missing retrieval time", change: func(input *SaveCompanyResearchInput) { input.RetrievedAt = time.Time{} },
			message: "Research retrieval time is required",
		},
		{
			name: "nil findings", change: func(input *SaveCompanyResearchInput) { input.Findings = nil },
			message: "Choose between 1 and 20 research findings to save",
		},
		{
			name: "empty findings", change: func(input *SaveCompanyResearchInput) { input.Findings = []CompanyResearchFinding{} },
			message: "Choose between 1 and 20 research findings to save",
		},
		{
			name: "too many findings", change: func(input *SaveCompanyResearchInput) {
				for len(input.Findings) < 21 {
					input.Findings = append(input.Findings, input.Findings[0])
				}
			},
			message: "Choose between 1 and 20 research findings to save",
		},
		{
			name: "unsupported field", change: func(input *SaveCompanyResearchInput) { input.Findings[0].Field = "logo" },
			message: "Research field must be sector, product, summary, or contact_email",
		},
		{
			name: "blank value", change: func(input *SaveCompanyResearchInput) { input.Findings[0].Value = " \t\n\u2003" },
			message: "Research value is required",
		},
		{
			name: "NUL value", change: func(input *SaveCompanyResearchInput) { input.Findings[0].Value = "Tools\x00" },
			message: "Research value contains invalid text",
		},
		{
			name: "long value", change: func(input *SaveCompanyResearchInput) { input.Findings[0].Value = strings.Repeat("ş", 1001) },
			message: "Research value must not exceed 1,000 characters",
		},
		{
			name: "blank evidence", change: func(input *SaveCompanyResearchInput) { input.Findings[0].Evidence = " \t\n\u2003" },
			message: "Research evidence is required",
		},
		{
			name: "NUL evidence", change: func(input *SaveCompanyResearchInput) { input.Findings[0].Evidence = "Tools\x00" },
			message: "Research evidence contains invalid text",
		},
		{
			name: "long evidence", change: func(input *SaveCompanyResearchInput) { input.Findings[0].Evidence = strings.Repeat("ş", 501) },
			message: "Research evidence must not exceed 500 characters",
		},
		{
			name: "relative source URL", change: func(input *SaveCompanyResearchInput) { input.Findings[0].SourceURL = "/about" },
			message: "Website URL must use HTTP or HTTPS",
		},
		{
			name: "source URL credentials", change: func(input *SaveCompanyResearchInput) {
				input.Findings[0].SourceURL = "https://user:secret@company.example/"
			},
			message: "Website URL must not include credentials",
		},
		{
			name: "long source URL", change: func(input *SaveCompanyResearchInput) {
				input.Findings[0].SourceURL = "https://company.example/" + strings.Repeat("x", 2048)
			},
			message: "Research source URL must not exceed 2,048 bytes",
		},
		{
			name: "long sector", change: func(input *SaveCompanyResearchInput) {
				input.Findings[0].Field, input.Findings[0].Value = "sector", strings.Repeat("ş", 201)
			},
			message: "Research sector must not exceed 200 characters",
		},
		{
			name: "invalid contact email", change: func(input *SaveCompanyResearchInput) { input.Findings[0].Field = "contact_email" },
			message: "Research contact email must be a valid email address of at most 254 bytes",
		},
		{
			name: "contact email missing from evidence", change: func(input *SaveCompanyResearchInput) {
				input.Findings[0].Field, input.Findings[0].Value = "contact_email", "hello@company.example"
			},
			message: "Research evidence must contain the complete contact email address",
		},
		{
			name: "invalid finding after a valid one", change: func(input *SaveCompanyResearchInput) {
				invalid := input.Findings[0]
				invalid.Field = "logo"
				input.Findings = append(input.Findings, invalid)
			},
			message: "Research field must be sector, product, summary, or contact_email",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := SaveCompanyResearchInput{
				RetrievedAt: time.Date(2026, 12, 8, 12, 30, 45, 0, time.UTC),
				Findings: []CompanyResearchFinding{{
					Field: "product", Value: "Tools", SourceURL: "https://company.example/", Evidence: "We build tools.",
				}},
			}
			test.change(&input)
			body, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			response := request(server, "POST", "/api/companies/"+testID+"/research/findings", string(body), cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusUnprocessableEntity || len(result) != 1 ||
				result["error"] != test.message || store.researchSaveCalls != 0 {
				t.Fatalf("invalid input reached storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.researchSaveCalls)
			}
		})
	}
}

func TestHandleSaveCompanyResearchRequiresSessionAndCSRF(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	expiredCookie := &http.Cookie{Name: cookie.Name, Value: "expired-research-save-session"}
	expired := server.sessions[cookie.Value]
	expired.Expires = time.Now().Add(-time.Minute)
	server.sessions[expiredCookie.Value] = expired
	body := `{"retrieved_at":"2026-12-08T12:30:45Z","findings":[{"field":"product","value":"Tools","source_url":"https://company.example/","evidence":"We build tools."}]}`
	for _, test := range []struct {
		name            string
		cookie          *http.Cookie
		csrf            string
		origin          string
		requestDeletion bool
		status          int
		message         string
	}{
		{
			name: "missing session", csrf: csrf, origin: "http://localhost:8080",
			status: http.StatusUnauthorized, message: "Sign in to continue",
		},
		{
			name: "unknown session", cookie: &http.Cookie{Name: cookie.Name, Value: "unknown"}, csrf: csrf, origin: "http://localhost:8080",
			status: http.StatusUnauthorized, message: "Sign in to continue",
		},
		{
			name: "expired session", cookie: expiredCookie, csrf: csrf, origin: "http://localhost:8080",
			status: http.StatusUnauthorized, message: "Sign in to continue",
		},
		{
			name: "missing CSRF token", cookie: cookie, origin: "http://localhost:8080",
			status: http.StatusForbidden, message: "Session validation failed. Refresh and try again.",
		},
		{
			name: "incorrect CSRF token", cookie: cookie, csrf: "incorrect", origin: "http://localhost:8080",
			status: http.StatusForbidden, message: "Session validation failed. Refresh and try again.",
		},
		{
			name: "missing origin", cookie: cookie, csrf: csrf,
			status: http.StatusForbidden, message: "Session validation failed. Refresh and try again.",
		},
		{
			name: "incorrect origin", cookie: cookie, csrf: csrf, origin: "https://other.example",
			status: http.StatusForbidden, message: "Session validation failed. Refresh and try again.",
		},
		{
			name: "deleting account", cookie: cookie, csrf: csrf, origin: "http://localhost:8080", requestDeletion: true,
			status: http.StatusNotFound, message: "Record not found",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.requestDeletion {
				if err := server.accounts.RequestDeletion(context.Background(), accountID); err != nil {
					t.Fatal(err)
				}
			}
			r := httptest.NewRequest("POST", "http://localhost:8080/api/companies/"+testID+"/research/findings", strings.NewReader(body))
			r.RemoteAddr = "127.0.0.1:12345"
			r.Header.Set("Content-Type", "application/json")
			if test.origin != "" {
				r.Header.Set("Origin", test.origin)
			}
			if test.csrf != "" {
				r.Header.Set("X-CSRF-Token", test.csrf)
			}
			if test.cookie != nil {
				r.AddCookie(test.cookie)
			}
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, r)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 || result["error"] != test.message || store.researchSaveCalls != 0 {
				t.Fatalf("unauthorized request reached storage or returned the wrong error: %d %s; store calls: %d", response.Code, response.Body.String(), store.researchSaveCalls)
			}
		})
	}
}

func TestHandleSaveCompanyResearchHandlesStoreErrors(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	accountID := server.sessions[cookie.Value].AccountID
	input := SaveCompanyResearchInput{
		RetrievedAt: time.Date(2026, 12, 8, 12, 30, 45, 0, time.UTC),
		Findings: []CompanyResearchFinding{{
			Field: "product", Value: "Tools", SourceURL: "https://company.example/", Evidence: "We build tools.",
		}},
	}
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	store.savedCompanyResearch = []SavedCompanyResearchFinding{{
		FindingID: testID, CompanyID: testID, Field: "summary", Value: "Private company details",
		SourceURL: "https://private.example/research", Evidence: "Private research evidence",
		RetrievedAt: input.RetrievedAt, CreatedAt: input.RetrievedAt.Add(time.Hour),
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
			calls := store.researchSaveCalls
			response := request(server, "POST", "/api/companies/"+testID+"/research/findings", string(body), cookie, csrf)
			var result map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != test.status || len(result) != 1 || result["error"] != test.message {
				t.Fatalf("unexpected research save error response: %d %s", response.Code, response.Body.String())
			}
			if store.researchSaveCalls != calls+1 || store.researchSaveCompanyID != testID || store.researchSaveAccountID != accountID ||
				!store.researchSaveInput.RetrievedAt.Equal(input.RetrievedAt) || len(store.researchSaveInput.Findings) != 1 ||
				store.researchSaveInput.Findings[0] != input.Findings[0] {
				t.Fatalf("wrong storage request: company=%s account=%s calls=%d input=%+v", store.researchSaveCompanyID, store.researchSaveAccountID, store.researchSaveCalls, store.researchSaveInput)
			}
		})
	}
}
