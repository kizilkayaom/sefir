package webapp

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

type CompanyResearchFinding struct {
	Field     string `json:"field"`
	Value     string `json:"value"`
	SourceURL string `json:"source_url"`
	Evidence  string `json:"evidence"`
}

type CompanyResearchResult struct {
	WebsiteURL  string                   `json:"website_url"`
	RetrievedAt time.Time                `json:"retrieved_at"`
	Findings    []CompanyResearchFinding `json:"findings"`
}

type SavedCompanyResearchFinding struct {
	FindingID   string    `json:"finding_id"`
	CompanyID   string    `json:"company_id"`
	Field       string    `json:"field"`
	Value       string    `json:"value"`
	SourceURL   string    `json:"source_url"`
	Evidence    string    `json:"evidence"`
	RetrievedAt time.Time `json:"retrieved_at"`
	CreatedAt   time.Time `json:"created_at"`
}

type SaveCompanyResearchInput struct {
	RetrievedAt time.Time                `json:"retrieved_at"`
	Findings    []CompanyResearchFinding `json:"findings"`
}

func validateSaveCompanyResearchInput(input SaveCompanyResearchInput) error {
	if input.RetrievedAt.IsZero() {
		return errors.New("Research retrieval time is required")
	}
	if len(input.Findings) < 1 || len(input.Findings) > 20 {
		return errors.New("Choose between 1 and 20 research findings to save")
	}
	for _, finding := range input.Findings {
		if !utf8.ValidString(finding.Value) || strings.ContainsRune(finding.Value, '\x00') {
			return errors.New("Research value contains invalid text")
		}
		if strings.TrimSpace(finding.Value) == "" {
			return errors.New("Research value is required")
		}
		if utf8.RuneCountInString(finding.Value) > 1000 {
			return errors.New("Research value must not exceed 1,000 characters")
		}
		if !utf8.ValidString(finding.Evidence) || strings.ContainsRune(finding.Evidence, '\x00') {
			return errors.New("Research evidence contains invalid text")
		}
		if strings.TrimSpace(finding.Evidence) == "" {
			return errors.New("Research evidence is required")
		}
		if utf8.RuneCountInString(finding.Evidence) > 500 {
			return errors.New("Research evidence must not exceed 500 characters")
		}
		if len(finding.SourceURL) > 2048 {
			return errors.New("Research source URL must not exceed 2,048 bytes")
		}
		if _, err := parseCompanyResearchURL(finding.SourceURL); err != nil {
			return err
		}
		switch finding.Field {
		case "sector":
			if utf8.RuneCountInString(finding.Value) > 200 {
				return errors.New("Research sector must not exceed 200 characters")
			}
		case "product", "summary":
		case "contact_email":
			if !validEmail(finding.Value) {
				return errors.New("Research contact email must be a valid email address of at most 254 bytes")
			}
			if !containsCompleteCompanyEmail(finding.Evidence, finding.Value) {
				return errors.New("Research evidence must contain the complete contact email address")
			}
		default:
			return errors.New("Research field must be sector, product, summary, or contact_email")
		}
	}
	return nil
}

func researchCompany(
	ctx context.Context,
	client *http.Client,
	bridge Bridge,
	companyName, websiteURL, provider string,
) (CompanyResearchResult, error) {
	if err := ctx.Err(); err != nil {
		return CompanyResearchResult{}, err
	}
	companyName = strings.TrimSpace(companyName)
	if !utf8.ValidString(companyName) || strings.ContainsRune(companyName, '\x00') {
		return CompanyResearchResult{}, errors.New("Company name contains invalid text")
	}
	if length := utf8.RuneCountInString(companyName); length < 1 || length > 200 {
		return CompanyResearchResult{}, errors.New("Company name must be between 1 and 200 characters")
	}
	if bridge == nil {
		return CompanyResearchResult{}, errors.New("Company research bridge is required")
	}
	page, err := fetchCompanyResearchPage(ctx, client, websiteURL)
	if err != nil {
		return CompanyResearchResult{}, err
	}
	retrievedAt := time.Now().UTC()
	pageText, err := extractCompanyResearchText(ctx, page)
	if err != nil {
		return CompanyResearchResult{}, err
	}
	payload := map[string]string{
		"company_name": companyName,
		"website_url":  page.URL,
		"page_text":    pageText,
	}
	if provider = strings.TrimSpace(provider); provider != "" {
		payload["provider"] = provider
	}
	response, err := bridge.Call(ctx, "research_company", payload)
	if ctx.Err() != nil {
		return CompanyResearchResult{}, ctx.Err()
	}
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return CompanyResearchResult{}, context.Canceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return CompanyResearchResult{}, context.DeadlineExceeded
		}
		return CompanyResearchResult{}, errors.New("Company research failed")
	}
	suggestions, err := parseCompanyResearchSuggestions(response, pageText)
	if err != nil {
		return CompanyResearchResult{}, err
	}
	result := CompanyResearchResult{
		WebsiteURL:  page.URL,
		RetrievedAt: retrievedAt,
		Findings:    make([]CompanyResearchFinding, 0, len(suggestions)),
	}
	for _, suggestion := range suggestions {
		result.Findings = append(result.Findings, CompanyResearchFinding{
			Field:     suggestion.Field,
			Value:     suggestion.Value,
			SourceURL: page.URL,
			Evidence:  suggestion.Evidence,
		})
	}
	if err := ctx.Err(); err != nil {
		return CompanyResearchResult{}, err
	}
	return result, nil
}
