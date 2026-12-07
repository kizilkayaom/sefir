package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

type companyResearchLookupStore struct {
	Store
	lookup func(context.Context, string) (Company, error)
}

func (s companyResearchLookupStore) Company(ctx context.Context, id string) (Company, error) {
	return s.lookup(ctx, id)
}

func TestHandleResearchCompany(t *testing.T) {
	for _, test := range []struct {
		name     string
		body     string
		provider string
		empty    bool
	}{
		{name: "default", body: `{}`},
		{name: "empty provider", body: `{"provider":""}`},
		{name: "cohere", body: `{"provider":"cohere"}`, provider: "cohere"},
		{name: "anthropic", body: `{"provider":"anthropic"}`, provider: "anthropic"},
		{name: "openai", body: `{"provider":"openai"}`, provider: "openai"},
		{name: "openrouter", body: `{"provider":"openrouter"}`, provider: "openrouter"},
		{name: "empty findings", body: `{}`, empty: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, store, _, _ := fixture(t)
			if server.researchClient == nil {
				t.Fatal("server did not initialize its research client")
			}
			cookie, csrf := login(t, server)
			accountID := server.sessions[cookie.Value].AccountID
			website := "https://company.example/about"
			store.company = Company{CompanyID: testID, Name: "Example Tools", WebsiteURL: &website}
			original := store.company
			var lookupContext, bridgeContext context.Context
			server.store = companyResearchLookupStore{Store: store, lookup: func(ctx context.Context, id string) (Company, error) {
				lookupContext = ctx
				return store.Company(ctx, id)
			}}
			server.researchClient = companyResearchHTMLClient("<p>We build tools in İstanbul.</p>")
			transport := server.researchClient.Transport
			fetches := 0
			server.researchClient.Transport = companyResearchRoundTripper(func(req *http.Request) (*http.Response, error) {
				fetches++
				if req.URL.String() != website || contextAccount(req.Context()).ID != accountID || len(server.generating) != 1 {
					t.Fatal("website request lost the saved URL, account, or operation slot")
				}
				return transport.RoundTrip(req)
			})
			calls := 0
			server.bridge = companyResearchBridgeFunc(func(ctx context.Context, action string, payload any) (json.RawMessage, error) {
				calls++
				bridgeContext = ctx
				want := map[string]string{
					"company_name": "Example Tools",
					"website_url":  website,
					"page_text":    "We build tools in İstanbul.",
				}
				if test.provider != "" {
					want["provider"] = test.provider
				}
				if action != "research_company" || !reflect.DeepEqual(payload, want) || contextAccount(ctx).ID != accountID {
					t.Fatalf("unexpected research call: action=%q payload=%#v", action, payload)
				}
				if ctx.Err() != nil || lookupContext.Err() != context.Canceled || len(server.generating) != 1 {
					t.Fatal("research reused the cancelled lookup context or lost its operation slot")
				}
				if test.empty {
					return json.RawMessage(`{"findings":[]}`), nil
				}
				return json.RawMessage(`{"findings":[{"field":"product","value":"Tools","evidence":"We build tools in İstanbul."}]}`), nil
			})
			before := time.Now()
			response := request(server, "POST", "/api/companies/"+testID+"/research?account_id=foreign&website_url=https://untrusted.example", test.body, cookie, csrf)
			if response.Code != http.StatusOK {
				t.Fatalf("research: %d %s", response.Code, response.Body.String())
			}
			var result CompanyResearchResult
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.WebsiteURL != website || result.RetrievedAt.Before(before) || result.RetrievedAt.After(time.Now()) || result.Findings == nil {
				t.Fatalf("unexpected result metadata: %+v", result)
			}
			if test.empty {
				if len(result.Findings) != 0 {
					t.Fatal("empty response gained findings")
				}
			} else {
				want := CompanyResearchFinding{Field: "product", Value: "Tools", SourceURL: website, Evidence: "We build tools in İstanbul."}
				if len(result.Findings) != 1 || result.Findings[0] != want {
					t.Fatalf("unexpected findings: %+v", result.Findings)
				}
			}
			if store.companyLookupCalls != 1 || store.companyLookupID != testID || store.companyLookupAccountID != accountID || fetches != 1 || calls != 1 {
				t.Fatal("research did not use exactly one account-scoped lookup, fetch, and bridge call")
			}
			if store.companyLookupDeadline.Before(before.Add(5*time.Second)) || store.companyLookupDeadline.After(time.Now().Add(5*time.Second)) {
				t.Fatal("company lookup did not receive a five-second deadline")
			}
			deadline, ok := bridgeContext.Deadline()
			if !ok || deadline.Before(before.Add(120*time.Second)) || deadline.After(time.Now().Add(120*time.Second)) {
				t.Fatal("research did not receive a 120-second deadline")
			}
			if bridgeContext.Err() != context.Canceled || len(server.generating) != 0 {
				t.Fatal("research did not release its context or operation slot")
			}
			if !reflect.DeepEqual(store.company, original) || store.companyCreateCalls != 0 || store.companyUpdateCalls != 0 || store.companyDeleteCalls != 0 {
				t.Fatal("research changed stored company information")
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("research response is cacheable")
			}
		})
	}
}

func TestHandleResearchCompanyRejectsInvalidRequests(t *testing.T) {
	server, store, bridge, _ := fixture(t)
	cookie, csrf := login(t, server)
	server.researchClient = companyResearchHTMLClient("Tools")
	server.researchClient.Transport = companyResearchRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid request reached the website")
		return nil, nil
	})
	for _, test := range []struct {
		name        string
		id          string
		body        string
		contentType string
		status      int
	}{
		{name: "invalid ID", id: "not-a-uuid", body: `{}`, status: 400},
		{name: "missing JSON", body: "", status: 400},
		{name: "invalid JSON", body: `{`, status: 400},
		{name: "null", body: `null`, status: 400},
		{name: "array", body: `[]`, status: 400},
		{name: "extra JSON", body: `{} {}`, status: 400},
		{name: "URL override", body: `{"website_url":"https://untrusted.example"}`, status: 400},
		{name: "name override", body: `{"company_name":"Untrusted"}`, status: 400},
		{name: "account override", body: `{"account_id":"foreign"}`, status: 400},
		{name: "provider type", body: `{"provider":42}`, status: 400},
		{name: "unknown provider", body: `{"provider":"unknown"}`, status: 422},
		{name: "provider casing", body: `{"provider":"OPENAI"}`, status: 422},
		{name: "provider whitespace", body: `{"provider":" openai "}`, status: 422},
		{name: "oversized body", body: `{"provider":"` + strings.Repeat("a", 1<<20) + `"}`, status: 400},
		{name: "unsupported content type", body: `{}`, contentType: "text/plain", status: 415},
	} {
		t.Run(test.name, func(t *testing.T) {
			id := test.id
			if id == "" {
				id = testID
			}
			contentType := test.contentType
			if contentType == "" {
				contentType = "application/json"
			}
			r := httptest.NewRequest("POST", "http://localhost:8080/api/companies/"+id+"/research", strings.NewReader(test.body))
			r.AddCookie(cookie)
			r.Header.Set("Origin", server.config.Origin)
			r.Header.Set("Content-Type", contentType)
			r.Header.Set("X-CSRF-Token", csrf)
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, r)
			if response.Code != test.status || store.companyLookupCalls != 0 || len(bridge.calls) != 0 || len(server.generating) != 0 {
				t.Fatalf("invalid request reached dependencies or returned the wrong status: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestHandleResearchCompanyRequiresSessionAndCSRF(t *testing.T) {
	for _, test := range []struct {
		name     string
		status   int
		deleting bool
		prepare  func(*Server, *http.Request, *http.Cookie)
	}{
		{name: "missing session", status: 401, prepare: func(_ *Server, r *http.Request, _ *http.Cookie) { r.Header.Del("Cookie") }},
		{name: "unknown session", status: 401, prepare: func(_ *Server, r *http.Request, _ *http.Cookie) { r.Header.Set("Cookie", "sefir_session=unknown") }},
		{name: "expired session", status: 401, prepare: func(s *Server, _ *http.Request, cookie *http.Cookie) {
			value := s.sessions[cookie.Value]
			value.Expires = time.Now().Add(-time.Minute)
			s.sessions[cookie.Value] = value
		}},
		{name: "missing CSRF", status: 403, prepare: func(_ *Server, r *http.Request, _ *http.Cookie) { r.Header.Del("X-CSRF-Token") }},
		{name: "wrong CSRF", status: 403, prepare: func(_ *Server, r *http.Request, _ *http.Cookie) { r.Header.Set("X-CSRF-Token", "wrong") }},
		{name: "missing origin", status: 403, prepare: func(_ *Server, r *http.Request, _ *http.Cookie) { r.Header.Del("Origin") }},
		{name: "wrong origin", status: 403, prepare: func(_ *Server, r *http.Request, _ *http.Cookie) { r.Header.Set("Origin", "https://untrusted.example") }},
		{name: "deleting account", status: 404, deleting: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, store, bridge, _ := fixture(t)
			cookie, csrf := login(t, server)
			server.researchClient = companyResearchHTMLClient("Tools")
			server.researchClient.Transport = companyResearchRoundTripper(func(*http.Request) (*http.Response, error) {
				t.Fatal("unauthorized request reached the website")
				return nil, nil
			})
			r := httptest.NewRequest("POST", "http://localhost:8080/api/companies/"+testID+"/research", strings.NewReader(`{}`))
			r.AddCookie(cookie)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", server.config.Origin)
			r.Header.Set("X-CSRF-Token", csrf)
			if test.prepare != nil {
				test.prepare(server, r, cookie)
			}
			if test.deleting {
				if err := server.accounts.RequestDeletion(context.Background(), server.sessions[cookie.Value].AccountID); err != nil {
					t.Fatal(err)
				}
			}
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, r)
			if response.Code != test.status || store.companyLookupCalls != 0 || len(bridge.calls) != 0 || len(server.generating) != 0 {
				t.Fatalf("unauthorized request reached dependencies or returned the wrong status: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestHandleResearchCompanyStopsBeforeFetching(t *testing.T) {
	for _, test := range []struct {
		name       string
		website    string
		nilWebsite bool
		storeErr   error
		status     int
	}{
		{name: "missing or foreign company", website: "https://company.example/", storeErr: pgx.ErrNoRows, status: 404},
		{name: "database error", website: "https://company.example/", storeErr: errors.New("private database details"), status: 503},
		{name: "database timeout", website: "https://company.example/", storeErr: context.DeadlineExceeded, status: 504},
		{name: "null website", nilWebsite: true, status: 422},
		{name: "blank website", website: " \n", status: 422},
		{name: "relative website", website: "/about", status: 422},
		{name: "unsupported scheme", website: "file:///private", status: 422},
		{name: "embedded credentials", website: "https://private:secret@company.example/", status: 422},
		{name: "unsupported port", website: "https://company.example:8443/", status: 422},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, store, bridge, _ := fixture(t)
			cookie, csrf := login(t, server)
			store.company = Company{CompanyID: testID, Name: "Private company details", WebsiteURL: &test.website}
			if test.nilWebsite {
				store.company.WebsiteURL = nil
			}
			store.err = test.storeErr
			server.researchClient = companyResearchHTMLClient("Tools")
			server.researchClient.Transport = companyResearchRoundTripper(func(*http.Request) (*http.Response, error) {
				t.Fatal("failed company lookup or URL validation reached the website")
				return nil, nil
			})
			response := request(server, "POST", "/api/companies/"+testID+"/research", `{}`, cookie, csrf)
			if response.Code != test.status || strings.Contains(strings.ToLower(response.Body.String()), "private") || strings.Contains(response.Body.String(), "secret") {
				t.Fatalf("unexpected failure response: %d %s", response.Code, response.Body.String())
			}
			if store.companyLookupCalls != 1 || store.companyLookupAccountID != server.sessions[cookie.Value].AccountID || len(bridge.calls) != 0 || len(server.generating) != 0 {
				t.Fatal("failed company validation used the wrong account or reached the researcher")
			}
		})
	}
}

func TestHandleResearchCompanySharesOperationSlot(t *testing.T) {
	server, store, bridge, _ := fixture(t)
	cookie, csrf := login(t, server)
	website := "https://company.example/"
	store.company = Company{CompanyID: testID, Name: "Example", WebsiteURL: &website}
	bridge.result = json.RawMessage(`{"findings":[]}`)
	server.researchClient = companyResearchHTMLClient("<p>Tools</p>")
	transport := server.researchClient.Transport
	fetches := 0
	server.researchClient.Transport = companyResearchRoundTripper(func(req *http.Request) (*http.Response, error) {
		fetches++
		return transport.RoundTrip(req)
	})
	server.generating <- struct{}{}
	response := request(server, "POST", "/api/companies/"+testID+"/research", `{}`, cookie, csrf)
	if response.Code != http.StatusTooManyRequests || fetches != 0 || len(bridge.calls) != 0 || len(server.generating) != 1 {
		t.Fatalf("busy operation did not block research or lost its slot: %d %s", response.Code, response.Body.String())
	}
	<-server.generating
	response = request(server, "POST", "/api/companies/"+testID+"/research", `{}`, cookie, csrf)
	if response.Code != http.StatusOK || fetches != 1 || len(bridge.calls) != 1 || len(server.generating) != 0 {
		t.Fatalf("research did not resume after the slot was released: %d %s", response.Code, response.Body.String())
	}
}

func TestHandleResearchCompanyHandlesResearchErrors(t *testing.T) {
	for _, test := range []struct {
		name        string
		fetchErr    error
		body        string
		bridgeErr   error
		result      string
		status      int
		bridgeCalls int
	}{
		{name: "fetch failure", fetchErr: errors.New("private website details"), status: 502},
		{name: "fetch timeout", fetchErr: context.DeadlineExceeded, status: 504},
		{name: "unreadable website", body: "<script>private website details</script>", status: 502},
		{name: "provider unavailable", result: `{"error":"provider_unavailable"}`, status: 422, bridgeCalls: 1},
		{name: "bridge failure", bridgeErr: errors.New("private provider details"), status: 502, bridgeCalls: 1},
		{name: "bridge timeout", bridgeErr: context.DeadlineExceeded, status: 504, bridgeCalls: 1},
		{name: "invalid JSON", result: "private model details", status: 502, bridgeCalls: 1},
		{name: "invalid findings", result: `{"findings":null}`, status: 502, bridgeCalls: 1},
		{name: "unsupported evidence", result: `{"findings":[{"field":"product","value":"Tools","evidence":"private invented details"}]}`, status: 502, bridgeCalls: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, store, bridge, _ := fixture(t)
			cookie, csrf := login(t, server)
			website := "https://company.example/"
			store.company = Company{CompanyID: testID, Name: "Example", WebsiteURL: &website}
			body := test.body
			if body == "" {
				body = "<p>Tools</p>"
			}
			server.researchClient = companyResearchHTMLClient(body)
			if test.fetchErr != nil {
				server.researchClient.Transport = companyResearchRoundTripper(func(*http.Request) (*http.Response, error) {
					return nil, test.fetchErr
				})
			}
			bridge.result, bridge.err = json.RawMessage(test.result), test.bridgeErr
			response := request(server, "POST", "/api/companies/"+testID+"/research", `{}`, cookie, csrf)
			if response.Code != test.status || strings.Contains(response.Body.String(), "private") {
				t.Fatalf("unexpected error response: %d %s", response.Code, response.Body.String())
			}
			if len(bridge.calls) != test.bridgeCalls || len(server.generating) != 0 || store.companyUpdateCalls != 0 {
				t.Fatal("failed research made unexpected AI calls, saved findings, or kept its slot")
			}
		})
	}
}

func TestHandleResearchCompanyCancellation(t *testing.T) {
	for _, stage := range []string{"before lookup", "during lookup", "during fetch", "during bridge"} {
		t.Run(stage, func(t *testing.T) {
			server, store, _, _ := fixture(t)
			cookie, csrf := login(t, server)
			website := "https://company.example/"
			store.company = Company{CompanyID: testID, Name: "Example", WebsiteURL: &website}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			server.store = companyResearchLookupStore{Store: store, lookup: func(ctx context.Context, id string) (Company, error) {
				if stage == "during lookup" {
					cancel()
				}
				return store.Company(ctx, id)
			}}
			server.researchClient = companyResearchHTMLClient("<p>Tools</p>")
			transport := server.researchClient.Transport
			fetches, bridgeCalls := 0, 0
			server.researchClient.Transport = companyResearchRoundTripper(func(req *http.Request) (*http.Response, error) {
				fetches++
				if stage == "during fetch" {
					cancel()
				}
				return transport.RoundTrip(req)
			})
			server.bridge = companyResearchBridgeFunc(func(context.Context, string, any) (json.RawMessage, error) {
				bridgeCalls++
				cancel()
				return json.RawMessage(`{"findings":[]}`), nil
			})
			r := httptest.NewRequest("POST", "http://localhost:8080/api/companies/"+testID+"/research", strings.NewReader(`{}`)).WithContext(ctx)
			r.AddCookie(cookie)
			r.Header.Set("Origin", server.config.Origin)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-CSRF-Token", csrf)
			if stage == "before lookup" {
				cancel()
			}
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, r)
			if response.Body.Len() != 0 || response.Header().Get("Content-Type") != "" || len(server.generating) != 0 {
				t.Fatalf("cancelled research wrote a response or retained its slot: %s", response.Body.String())
			}
			wantLookups, wantFetches, wantBridgeCalls := 1, 0, 0
			if stage == "before lookup" {
				wantLookups = 0
			}
			if stage == "during fetch" || stage == "during bridge" {
				wantFetches = 1
			}
			if stage == "during bridge" {
				wantBridgeCalls = 1
			}
			if store.companyLookupCalls != wantLookups || fetches != wantFetches || bridgeCalls != wantBridgeCalls {
				t.Fatalf("cancellation reached later stages: lookups=%d fetches=%d bridge=%d", store.companyLookupCalls, fetches, bridgeCalls)
			}
		})
	}
}
