package webapp

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestParseCompanyResearchSuggestionsRejectsInvalidResponses(t *testing.T) {
	for _, test := range []struct {
		name     string
		response string
	}{
		{"empty", ""},
		{"blank", " \n\t"},
		{"invalid JSON", "private response details"},
		{"null", "null"},
		{"array", "[]"},
		{"missing findings", "{}"},
		{"null findings", `{"findings":null}`},
		{"object findings", `{"findings":{}}`},
		{"null finding", `{"findings":[null]}`},
		{"wrong case", `{"Findings":[]}`},
		{"duplicate findings", `{"findings":null,"findings":[]}`},
		{"extra field", `{"findings":[],"private":"private response details"}`},
		{"extra document", `{"findings":[]} {"findings":[]}`},
		{"trailing data", `{"findings":[]} private response details`},
		{"unterminated object", `{"findings":[]`},
		{"mixed success and error", `{"findings":[],"error":"provider_unavailable"}`},
		{"null error", `{"error":null}`},
		{"blank error", `{"error":""}`},
		{"unknown error", `{"error":"private response details"}`},
		{"missing field", `{"findings":[{"value":"Tools","evidence":"Tools"}]}`},
		{"missing value", `{"findings":[{"field":"product","evidence":"Tools"}]}`},
		{"missing evidence", `{"findings":[{"field":"product","value":"Tools"}]}`},
		{"wrong field case", `{"findings":[{"Field":"product","value":"Tools","evidence":"Tools"}]}`},
		{"unknown field", `{"findings":[{"field":"logo","value":"Tools","evidence":"Tools"}]}`},
		{"blank value", `{"findings":[{"field":"product","value":" \n","evidence":"Tools"}]}`},
		{"null value", `{"findings":[{"field":"product","value":null,"evidence":"Tools"}]}`},
		{"number value", `{"findings":[{"field":"product","value":42,"evidence":"Tools"}]}`},
		{"blank evidence", `{"findings":[{"field":"product","value":"Tools","evidence":" "}]}`},
		{"null evidence", `{"findings":[{"field":"product","value":"Tools","evidence":null}]}`},
		{"NUL value", `{"findings":[{"field":"product","value":"Tools\u0000","evidence":"Tools"}]}`},
		{"NUL evidence", `{"findings":[{"field":"product","value":"Tools","evidence":"Tools\u0000"}]}`},
		{"invented evidence", `{"findings":[{"field":"product","value":"Tools","evidence":"Invented"}]}`},
		{"different evidence case", `{"findings":[{"field":"product","value":"Tools","evidence":"tools"}]}`},
		{"noncontiguous evidence", `{"findings":[{"field":"product","value":"Tools","evidence":"Tools İstanbul"}]}`},
		{"duplicate value", `{"findings":[{"field":"product","value":"Invented","value":"Tools","evidence":"Tools"}]}`},
		{"model source URL", `{"findings":[{"field":"product","value":"Tools","evidence":"Tools","source_url":"https://untrusted.example/"}]}`},
		{"model retrieval time", `{"findings":[],"retrieved_at":"2000-01-01T00:00:00Z"}`},
		{"invalid UTF-8", "{\"findings\":[{\"field\":\"product\",\"value\":\"\xff\",\"evidence\":\"Tools\"}]}"},
	} {
		t.Run(test.name, func(t *testing.T) {
			findings, err := parseCompanyResearchSuggestions(json.RawMessage(test.response), "Tools in İstanbul. Tools\x00")
			if !errors.Is(err, errCompanyResearchInvalidResponse) || findings != nil {
				t.Fatalf("invalid response was not rejected safely: findings=%+v error=%v", findings, err)
			}
		})
	}
}

func TestParseCompanyResearchSuggestionsLimits(t *testing.T) {
	for _, test := range []struct {
		name     string
		field    string
		value    string
		evidence string
		count    int
		padding  int
		reject   bool
	}{
		{name: "sector at limit", field: "sector", value: strings.Repeat("ğ", 200), evidence: "Tools", count: 1},
		{name: "sector over limit", field: "sector", value: strings.Repeat("ğ", 201), evidence: "Tools", count: 1, reject: true},
		{name: "product at limit", field: "product", value: strings.Repeat("ğ", 1000), evidence: "Tools", count: 1},
		{name: "product over limit", field: "product", value: strings.Repeat("ğ", 1001), evidence: "Tools", count: 1, reject: true},
		{name: "summary at limit", field: "summary", value: strings.Repeat("ğ", 1000), evidence: "Tools", count: 1},
		{name: "summary over limit", field: "summary", value: strings.Repeat("ğ", 1001), evidence: "Tools", count: 1, reject: true},
		{name: "evidence at limit", field: "product", value: "Tools", evidence: strings.Repeat("ğ", 500), count: 1},
		{name: "evidence over limit", field: "product", value: "Tools", evidence: strings.Repeat("ğ", 501), count: 1, reject: true},
		{name: "findings at limit", field: "product", value: "Tools", evidence: "Tools", count: 20},
		{name: "findings over limit", field: "product", value: "Tools", evidence: "Tools", count: 21, reject: true},
		{name: "response at byte limit", field: "product", value: "İstanbul tools", evidence: "Tools", count: 1, padding: maxCompanyResearchResponseBytes},
		{name: "response over byte limit", field: "product", value: "İstanbul tools", evidence: "Tools", count: 1, padding: maxCompanyResearchResponseBytes + 1, reject: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			items := make([]companyResearchSuggestion, test.count)
			for i := range items {
				items[i] = companyResearchSuggestion{Field: test.field, Value: test.value, Evidence: test.evidence}
			}
			response, err := json.Marshal(map[string]any{"findings": items})
			if err != nil {
				t.Fatal(err)
			}
			if test.padding > 0 {
				response = append(response, strings.Repeat(" ", test.padding-len(response))...)
			}
			findings, err := parseCompanyResearchSuggestions(response, test.evidence)
			if test.reject {
				if !errors.Is(err, errCompanyResearchInvalidResponse) || findings != nil {
					t.Fatalf("oversized response was not rejected: findings=%+v error=%v", findings, err)
				}
				return
			}
			if err != nil || len(findings) != test.count || findings[0] != items[0] {
				t.Fatalf("valid boundary response was rejected or changed: findings=%+v error=%v", findings, err)
			}
		})
	}
}

func TestCompanyResearchEmailEvidence(t *testing.T) {
	const address = "sales@company.example"
	for _, test := range []struct {
		name     string
		value    string
		evidence string
		pageText string
		valid    bool
	}{
		{name: "complete address", value: address, evidence: address, valid: true},
		{name: "sentence punctuation", value: address, evidence: "Contact " + address + ".", valid: true},
		{name: "angle brackets", value: address, evidence: "Contact <" + address + ">", valid: true},
		{name: "quoted address", value: address, evidence: `Contact "` + address + `"`, valid: true},
		{name: "Unicode whitespace", value: address, evidence: "Contact\u00a0" + address + "\u2003today", valid: true},
		{name: "later complete match", value: address, evidence: "not-" + address + ", " + address, valid: true},
		{name: "prefix", value: address, evidence: "not-" + address},
		{name: "dotted prefix", value: address, evidence: "team." + address},
		{name: "plus prefix", value: address, evidence: "team+" + address},
		{name: "Unicode prefix", value: address, evidence: "ğ" + address},
		{name: "backslash prefix", value: address, evidence: `\` + address},
		{name: "domain suffix", value: address, evidence: address + ".invalid"},
		{name: "Unicode suffix", value: address, evidence: address + "ğ"},
		{name: "extra at sign", value: address, evidence: address + "@invalid.example"},
		{name: "quoted longer local", value: address, evidence: `"team ` + address + `"@other.example`},
		{name: "substring quote", value: address, evidence: address, pageText: "not-" + address},
		{name: "unsupported address", value: address, evidence: "Contact support@company.example"},
		{name: "invalid syntax", value: "not-an-email", evidence: "Contact not-an-email"},
		{name: "display name", value: "Sales <" + address + ">", evidence: "Sales <" + address + ">"},
		{name: "newline", value: address + "\n", evidence: address + "\n"},
		{name: "carriage return", value: address + "\r", evidence: address + "\r"},
		{name: "at email byte limit", value: strings.Repeat("a", 64) + "@" + strings.Repeat("b", 185) + ".com", valid: true},
		{name: "over email byte limit", value: strings.Repeat("a", 64) + "@" + strings.Repeat("b", 186) + ".com"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.evidence == "" {
				test.evidence = test.value
			}
			if test.pageText == "" {
				test.pageText = test.evidence
			}
			finding := companyResearchSuggestion{Field: "contact_email", Value: test.value, Evidence: test.evidence}
			response, err := json.Marshal(map[string]any{"findings": []companyResearchSuggestion{finding}})
			if err != nil {
				t.Fatal(err)
			}
			findings, err := parseCompanyResearchSuggestions(response, test.pageText)
			if !test.valid {
				if !errors.Is(err, errCompanyResearchInvalidResponse) || findings != nil {
					t.Fatalf("unsupported address was accepted: findings=%+v error=%v", findings, err)
				}
				return
			}
			if err != nil || len(findings) != 1 || findings[0] != finding {
				t.Fatalf("supported address was rejected or changed: findings=%+v error=%v", findings, err)
			}
		})
	}
}
