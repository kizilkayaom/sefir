package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kizilkayaom/sefir/mcp/internal/catalogue"
)

func companyDraftData() (Company, []SavedCompanyResearchFinding) {
	website, sector := "https://company.example/about", "Developer tools"
	summary, email := "  Builds tools in İstanbul.\nSupports distributed teams.  ", "company@example.com"
	company := Company{
		CompanyID: "22222222-2222-4222-8222-222222222222", Name: "Örnek Company",
		WebsiteURL: &website, Sector: &sector, Summary: &summary, ContactEmail: &email,
	}
	retrieved := time.Date(2026, 12, 7, 9, 30, 0, 123456000, time.UTC)
	findings := make([]SavedCompanyResearchFinding, 20)
	for index := range findings {
		findings[index] = SavedCompanyResearchFinding{
			FindingID: fmt.Sprintf("44444444-4444-4444-8444-%012d", index+1), CompanyID: company.CompanyID,
			Field: "product", Value: fmt.Sprintf("Tool %d — résumé support", index+1),
			SourceURL: website, Evidence: "  Fictional evidence in İstanbul.\nPreserve spacing.  ",
			RetrievedAt: retrieved, CreatedAt: retrieved.Add(time.Duration(20-index) * time.Minute),
		}
	}
	return company, findings
}

func TestDraftCompanyContext(t *testing.T) {
	company, findings := companyDraftData()
	for _, test := range []struct {
		name     string
		linked   bool
		findings []SavedCompanyResearchFinding
		nullable bool
	}{
		{name: "unlinked contact"},
		{name: "twenty saved findings", linked: true, findings: findings},
		{name: "nil findings", linked: true},
		{name: "empty findings", linked: true, findings: []SavedCompanyResearchFinding{}},
		{name: "nullable company fields", linked: true, findings: findings[:1], nullable: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &fakeStore{company: company, companyFindings: test.findings}
			if test.nullable {
				store.company.WebsiteURL, store.company.Sector, store.company.Summary = nil, nil, nil
			}
			server := &Server{store: store}
			accountID := "33333333-3333-4333-8333-333333333333"
			ctx := withAccount(context.Background(), Account{ID: accountID})
			var companyID *string
			if test.linked {
				companyID = &company.CompanyID
			}
			before := time.Now()
			got, err := server.draftCompanyContext(ctx, companyID)
			if err != nil {
				t.Fatal(err)
			}
			if !test.linked {
				if got != nil || store.companyLookupCalls != 0 || store.companyFindingsCalls != 0 {
					t.Fatal("unlinked contact loaded company context")
				}
				return
			}
			wantFindings := test.findings
			if wantFindings == nil {
				wantFindings = []SavedCompanyResearchFinding{}
			}
			want := &CompanyDraftContext{
				CompanyID: company.CompanyID, Name: company.Name, WebsiteURL: store.company.WebsiteURL,
				Sector: store.company.Sector, Summary: store.company.Summary, Findings: wantFindings,
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("company context = %+v, want %+v", got, want)
			}
			if store.companyLookupCalls != 1 || store.companyFindingsCalls != 1 ||
				store.companyLookupID != company.CompanyID || store.companyFindingsID != company.CompanyID ||
				store.companyLookupAccountID != accountID || store.companyFindingsAccountID != accountID {
				t.Fatal("company lookups lost the company or account context")
			}
			if store.limit != 20 || store.offset != 0 {
				t.Fatalf("finding pagination = %d, %d; want 20, 0", store.limit, store.offset)
			}
			if store.companyLookupDeadline.Before(before.Add(5*time.Second)) ||
				store.companyLookupDeadline.After(time.Now().Add(5*time.Second)) ||
				!store.companyFindingsDeadline.Equal(store.companyLookupDeadline) {
				t.Fatal("lookups must share one five-second deadline")
			}
			data, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var payload map[string]json.RawMessage
			if err := json.Unmarshal(data, &payload); err != nil {
				t.Fatal(err)
			}
			if len(payload) != 6 {
				t.Fatalf("unexpected company context fields: %s", data)
			}
			for _, key := range []string{"company_id", "name", "website_url", "sector", "summary", "findings"} {
				if _, ok := payload[key]; !ok {
					t.Fatalf("missing company context field %q", key)
				}
			}
			if len(wantFindings) == 0 && string(payload["findings"]) != "[]" {
				t.Fatalf("empty findings = %s, want []", payload["findings"])
			}
			if test.nullable {
				for _, key := range []string{"website_url", "sector", "summary"} {
					if string(payload[key]) != "null" {
						t.Fatalf("%s = %s, want null", key, payload[key])
					}
				}
			}
		})
	}
}

func TestDraftCompanyContextPropagatesLookupErrors(t *testing.T) {
	company, findings := companyDraftData()
	for _, stage := range []string{"company", "findings"} {
		for _, failure := range []struct {
			name string
			err  error
		}{
			{name: "missing record", err: fmt.Errorf("lookup: %w", pgx.ErrNoRows)},
			{name: "database error", err: errors.New("private database details")},
			{name: "cancellation", err: context.Canceled},
			{name: "timeout", err: context.DeadlineExceeded},
		} {
			t.Run(stage+"/"+failure.name, func(t *testing.T) {
				store := &fakeStore{company: company, companyFindings: findings}
				wantFindingsCalls := 1
				if stage == "company" {
					store.companyLookupErr = failure.err
					wantFindingsCalls = 0
				} else {
					store.companyFindingsErr = failure.err
				}
				server := &Server{store: store}
				got, err := server.draftCompanyContext(context.Background(), &company.CompanyID)
				if got != nil || !errors.Is(err, failure.err) {
					t.Fatalf("lookup returned partial context or changed error: %+v, %v", got, err)
				}
				if store.companyLookupCalls != 1 || store.companyFindingsCalls != wantFindingsCalls {
					t.Fatal("continued loading context after a lookup failed")
				}
			})
		}
	}
}

func TestDraftCompanyContextHonorsParentDeadline(t *testing.T) {
	company, findings := companyDraftData()
	store := &fakeStore{company: company, companyFindings: findings}
	server := &Server{store: store}
	deadline := time.Now().Add(2 * time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	got, err := server.draftCompanyContext(ctx, &company.CompanyID)
	if err != nil || got == nil {
		t.Fatalf("company context = %+v, %v", got, err)
	}
	if !store.companyLookupDeadline.Equal(deadline) || !store.companyFindingsDeadline.Equal(deadline) {
		t.Fatal("company lookups extended the parent deadline")
	}
	if ctx.Err() != nil {
		t.Fatal("company lookup canceled the generation context")
	}
}

func TestDraftCompanyContextRejectsCanceledContext(t *testing.T) {
	for _, expired := range []bool{false, true} {
		t.Run(fmt.Sprintf("expired=%t", expired), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			wantErr := context.Canceled
			if expired {
				ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				defer cancel()
				wantErr = context.DeadlineExceeded
			}
			company, _ := companyDraftData()
			store := &fakeStore{company: company}
			server := &Server{store: store}
			got, err := server.draftCompanyContext(ctx, &company.CompanyID)
			if got != nil || !errors.Is(err, wantErr) || store.companyLookupCalls != 0 || store.companyFindingsCalls != 0 {
				t.Fatalf("canceled lookup did work: %+v, %v", got, err)
			}
		})
	}
}

func TestGenerateIncludesCompanyContext(t *testing.T) {
	for _, test := range []struct {
		name   string
		linked bool
		empty  bool
		custom bool
	}{
		{name: "unlinked contact"},
		{name: "linked contact", linked: true},
		{name: "company without findings", linked: true, empty: true},
		{name: "custom writing style", linked: true, custom: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, store, bridge, _ := fixture(t)
			cookie, csrf := login(t, server)
			store.company, store.companyFindings = companyDraftData()
			name, email := "Alex Example", "alex@example.com"
			contact := catalogue.Contact{ID: testID, Name: &name, Email: &email}
			if test.linked {
				contact.CompanyID = &store.company.CompanyID
			}
			store.confirmedContact = &contact
			if test.empty {
				store.companyFindings = nil
			}
			input := map[string]any{"contact_id": testID, "cv_text": "Fictional résumé\nBackend engineer", "provider": "openai"}
			presetID, revision := "formal", 1
			if test.custom {
				store.writingStyle = WritingStyleProfile{
					ProfileID: "55555555-5555-4555-8555-555555555555", Revision: 3,
					Name: "Concise", Language: "en", Content: "Use short sentences.",
				}
				input["profile_id"] = store.writingStyle.ProfileID
				presetID, revision = "custom:"+store.writingStyle.ProfileID, store.writingStyle.Revision
			} else {
				input["preset_id"] = presetID
			}
			result, err := json.Marshal(map[string]any{
				"subject": "Hello", "body": "Fictional draft", "preset_id": presetID, "preset_revision": revision,
			})
			if err != nil {
				t.Fatal(err)
			}
			bridge.result = result
			body, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			response := request(server, "POST", "/api/drafts", string(body), cookie, csrf)
			if response.Code != http.StatusCreated || len(bridge.calls) != 1 || bridge.calls[0] != "generate" {
				t.Fatalf("generation: %d %s, calls %v", response.Code, response.Body.String(), bridge.calls)
			}
			payload := bridge.payloads[0].(map[string]any)
			if !reflect.DeepEqual(payload["contact"], contact) || payload["cv_text"] != input["cv_text"] || payload["provider"] != "openai" {
				t.Fatalf("company context changed draft inputs: %#v", payload)
			}
			if test.custom {
				if !reflect.DeepEqual(payload["custom_profile"], map[string]any{
					"profile_id": store.writingStyle.ProfileID, "revision": 3,
					"name": "Concise", "language": "en", "content": "Use short sentences.",
				}) {
					t.Fatalf("writing profile changed: %#v", payload["custom_profile"])
				}
			} else if payload["preset_id"] != presetID {
				t.Fatal("writing preset changed")
			}
			if test.linked {
				got, ok := payload["company_context"].(*CompanyDraftContext)
				wantFindings := store.companyFindings
				if wantFindings == nil {
					wantFindings = []SavedCompanyResearchFinding{}
				}
				want := &CompanyDraftContext{
					CompanyID: store.company.CompanyID, Name: store.company.Name, WebsiteURL: store.company.WebsiteURL,
					Sector: store.company.Sector, Summary: store.company.Summary, Findings: wantFindings,
				}
				if !ok || !reflect.DeepEqual(got, want) {
					t.Fatalf("generation company context = %+v, want %+v", got, want)
				}
				accountID := server.sessions[cookie.Value].AccountID
				if store.companyLookupID != *contact.CompanyID || store.companyFindingsID != *contact.CompanyID ||
					store.companyLookupAccountID != accountID || store.companyFindingsAccountID != accountID ||
					store.companyLookupCalls != 1 || store.companyFindingsCalls != 1 || store.limit != 20 || store.offset != 0 {
					t.Fatal("generation loaded another company, account, or findings page")
				}
			} else {
				if _, exists := payload["company_context"]; exists || store.companyLookupCalls != 0 || store.companyFindingsCalls != 0 {
					t.Fatal("unlinked contact included company context")
				}
			}
			if store.draftCreateCalls != 1 || store.draftInput.ContactID != testID || store.draftInput.Subject != "Hello" ||
				store.draftInput.Body != "Fictional draft" || store.draftInput.PresetID == nil ||
				*store.draftInput.PresetID != presetID || store.draftInput.PresetRevision == nil || *store.draftInput.PresetRevision != revision {
				t.Fatalf("draft was not saved correctly: %+v", store.draftInput)
			}
		})
	}
}

func TestGenerateStopsOnCompanyLookupErrors(t *testing.T) {
	for _, stage := range []string{"company", "findings"} {
		for _, failure := range []struct {
			name    string
			err     error
			status  int
			message string
		}{
			{name: "missing record", err: fmt.Errorf("private lookup: %w", pgx.ErrNoRows), status: 404, message: "Record not found"},
			{name: "database error", err: errors.New("private database details"), status: 503, message: "Database operation failed. Please try again."},
			{name: "timeout", err: context.DeadlineExceeded, status: 503, message: "Database operation failed. Please try again."},
		} {
			t.Run(stage+"/"+failure.name, func(t *testing.T) {
				server, store, bridge, _ := fixture(t)
				cookie, csrf := login(t, server)
				store.company, store.companyFindings = companyDraftData()
				name := "Alex Example"
				store.confirmedContact = &catalogue.Contact{ID: testID, Name: &name, CompanyID: &store.company.CompanyID}
				wantFindingsCalls := 1
				if stage == "company" {
					store.companyLookupErr = failure.err
					wantFindingsCalls = 0
				} else {
					store.companyFindingsErr = failure.err
				}
				body := `{"contact_id":"` + testID + `","cv_text":"Fictional résumé","preset_id":"formal"}`
				response := request(server, "POST", "/api/drafts", body, cookie, csrf)
				var result struct {
					Error string
				}
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if response.Code != failure.status || result.Error != failure.message || strings.Contains(response.Body.String(), "private") {
					t.Fatalf("lookup failure: %d %s", response.Code, response.Body.String())
				}
				if len(bridge.calls) != 0 || store.draftCreateCalls != 0 || len(server.generating) != 0 {
					t.Fatal("failed lookup generated a draft or kept the generation slot")
				}
				if store.companyLookupCalls != 1 || store.companyFindingsCalls != wantFindingsCalls {
					t.Fatal("unexpected lookup calls after a failure")
				}
			})
		}
	}
}
