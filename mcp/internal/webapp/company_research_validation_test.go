package webapp

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestValidateSaveCompanyResearchInputPreservesFindings(t *testing.T) {
	const sourceURL = "https://company.example/about"
	input := SaveCompanyResearchInput{
		RetrievedAt: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC),
		Findings: []CompanyResearchFinding{
			{Field: "sector", Value: " Developer tools ", SourceURL: sourceURL, Evidence: " We build developer tools. "},
			{Field: "product", Value: "Tools", SourceURL: sourceURL, Evidence: "Tools\nfor developers"},
			{Field: "summary", Value: "Tools built in İstanbul.", SourceURL: sourceURL, Evidence: "Built in İstanbul.\u00a0"},
			{Field: "contact_email", Value: "hello@company.example", SourceURL: sourceURL, Evidence: " Contact <hello@company.example>. "},
		},
	}
	want := input
	want.Findings = slices.Clone(input.Findings)
	if err := validateSaveCompanyResearchInput(input); err != nil {
		t.Fatal(err)
	}
	if input.RetrievedAt != want.RetrievedAt || !slices.Equal(input.Findings, want.Findings) {
		t.Fatalf("validation changed the input: got %+v, want %+v", input, want)
	}
}

func TestValidateSaveCompanyResearchInputBatch(t *testing.T) {
	for _, test := range []struct {
		name        string
		count       int
		missingTime bool
		emptySlice  bool
		invalidLast bool
		reject      bool
	}{
		{name: "missing retrieval time", count: 1, missingTime: true, reject: true},
		{name: "nil findings", reject: true},
		{name: "empty findings", emptySlice: true, reject: true},
		{name: "one finding", count: 1},
		{name: "twenty findings", count: 20},
		{name: "twenty-one findings", count: 21, reject: true},
		{name: "invalid final finding", count: 20, invalidLast: true, reject: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := SaveCompanyResearchInput{RetrievedAt: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
			if test.missingTime {
				input.RetrievedAt = time.Time{}
			}
			if test.emptySlice {
				input.Findings = []CompanyResearchFinding{}
			}
			for range test.count {
				input.Findings = append(input.Findings, CompanyResearchFinding{
					Field: "product", Value: "Tools", SourceURL: "https://company.example/", Evidence: "We build tools.",
				})
			}
			if test.invalidLast {
				input.Findings[len(input.Findings)-1].Value = ""
			}
			err := validateSaveCompanyResearchInput(input)
			if (err != nil) != test.reject {
				t.Fatalf("validation error = %v, want rejection = %v", err, test.reject)
			}
		})
	}
}

func TestValidateSaveCompanyResearchInputLimits(t *testing.T) {
	const sourcePrefix = "https://company.example/"
	const emailPrefix = "contact@"
	for _, test := range []struct {
		name     string
		field    string
		value    string
		evidence string
		source   string
		reject   bool
	}{
		{name: "sector at limit", field: "sector", value: strings.Repeat("ğ", 200)},
		{name: "sector over limit", field: "sector", value: strings.Repeat("ğ", 201), reject: true},
		{name: "product at limit", field: "product", value: strings.Repeat("ğ", 1000)},
		{name: "product over limit", field: "product", value: strings.Repeat("ğ", 1001), reject: true},
		{name: "summary at limit", field: "summary", value: strings.Repeat("ğ", 1000)},
		{name: "summary over limit", field: "summary", value: strings.Repeat("ğ", 1001), reject: true},
		{name: "evidence at limit", evidence: strings.Repeat("ğ", 500)},
		{name: "evidence over limit", evidence: strings.Repeat("ğ", 501), reject: true},
		{name: "URL at byte limit", source: sourcePrefix + strings.Repeat("a", 2048-len(sourcePrefix))},
		{name: "URL over byte limit", source: sourcePrefix + strings.Repeat("a", 2049-len(sourcePrefix)), reject: true},
		{name: "Unicode URL at byte limit", source: sourcePrefix + strings.Repeat("ğ", (2048-len(sourcePrefix))/2)},
		{name: "Unicode URL over byte limit", source: sourcePrefix + strings.Repeat("ğ", (2048-len(sourcePrefix))/2) + "a", reject: true},
		{name: "URL padding over byte limit", source: sourcePrefix + strings.Repeat(" ", 2049-len(sourcePrefix)), reject: true},
		{name: "email at byte limit", field: "contact_email", value: emailPrefix + strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 50) + ".com"},
		{name: "email over byte limit", field: "contact_email", value: emailPrefix + strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 51) + ".com", reject: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			finding := CompanyResearchFinding{Field: test.field, Value: test.value, Evidence: test.evidence, SourceURL: test.source}
			if finding.Field == "" {
				finding.Field = "product"
			}
			if finding.Value == "" {
				finding.Value = "Tools"
			}
			if finding.Evidence == "" {
				finding.Evidence = "We build tools."
				if finding.Field == "contact_email" {
					finding.Evidence = "Contact " + finding.Value + "."
				}
			}
			if finding.SourceURL == "" {
				finding.SourceURL = sourcePrefix
			}
			input := SaveCompanyResearchInput{
				RetrievedAt: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC),
				Findings:    []CompanyResearchFinding{finding},
			}
			err := validateSaveCompanyResearchInput(input)
			if (err != nil) != test.reject {
				t.Fatalf("validation error = %v, want rejection = %v", err, test.reject)
			}
		})
	}
}

func TestValidateSaveCompanyResearchInputRejectsInvalidFindings(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*CompanyResearchFinding)
	}{
		{"empty value", func(f *CompanyResearchFinding) { f.Value = "" }},
		{"blank value", func(f *CompanyResearchFinding) { f.Value = " \t\n\u2003" }},
		{"invalid UTF-8 value", func(f *CompanyResearchFinding) { f.Value = "Tools\xff" }},
		{"NUL value", func(f *CompanyResearchFinding) { f.Value = "Tools\x00" }},
		{"empty evidence", func(f *CompanyResearchFinding) { f.Evidence = "" }},
		{"blank evidence", func(f *CompanyResearchFinding) { f.Evidence = " \t\n\u2003" }},
		{"invalid UTF-8 evidence", func(f *CompanyResearchFinding) { f.Evidence = "Tools\xff" }},
		{"NUL evidence", func(f *CompanyResearchFinding) { f.Evidence = "Tools\x00" }},
		{"empty URL", func(f *CompanyResearchFinding) { f.SourceURL = "" }},
		{"relative URL", func(f *CompanyResearchFinding) { f.SourceURL = "/about" }},
		{"invalid UTF-8 URL", func(f *CompanyResearchFinding) { f.SourceURL += "\xff" }},
		{"NUL URL", func(f *CompanyResearchFinding) { f.SourceURL += "\x00" }},
		{"unsupported URL scheme", func(f *CompanyResearchFinding) { f.SourceURL = "file:///private" }},
		{"URL credentials", func(f *CompanyResearchFinding) { f.SourceURL = "https://user:password@company.example/" }},
		{"empty field", func(f *CompanyResearchFinding) { f.Field = "" }},
		{"unknown field", func(f *CompanyResearchFinding) { f.Field = "logo" }},
		{"wrong field case", func(f *CompanyResearchFinding) { f.Field = "Product" }},
		{"padded field", func(f *CompanyResearchFinding) { f.Field = " product " }},
		{"invalid contact email", func(f *CompanyResearchFinding) { f.Field = "contact_email" }},
		{"unsupported contact email", func(f *CompanyResearchFinding) {
			f.Field, f.Value = "contact_email", "hello@company.example"
		}},
		{"partial contact email", func(f *CompanyResearchFinding) {
			f.Field, f.Value, f.Evidence = "contact_email", "hello@company.example", "Contact not-hello@company.example."
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := SaveCompanyResearchInput{
				RetrievedAt: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC),
				Findings: []CompanyResearchFinding{{
					Field: "product", Value: "Tools", SourceURL: "https://company.example/", Evidence: "We build tools.",
				}},
			}
			test.change(&input.Findings[0])
			if err := validateSaveCompanyResearchInput(input); err == nil {
				t.Fatal("invalid finding was accepted")
			}
		})
	}
}
