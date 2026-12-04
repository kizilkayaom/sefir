package webapp

import "time"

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
