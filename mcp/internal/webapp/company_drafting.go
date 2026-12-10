package webapp

import (
	"context"
	"time"
)

const maxDraftCompanyFindings = 20

type CompanyDraftContext struct {
	CompanyID  string                        `json:"company_id"`
	Name       string                        `json:"name"`
	WebsiteURL *string                       `json:"website_url"`
	Sector     *string                       `json:"sector"`
	Summary    *string                       `json:"summary"`
	Findings   []SavedCompanyResearchFinding `json:"findings"`
}

func (s *Server) draftCompanyContext(ctx context.Context, companyID *string) (*CompanyDraftContext, error) {
	if companyID == nil {
		return nil, nil
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := lookupCtx.Err(); err != nil {
		return nil, err
	}
	company, err := s.store.Company(lookupCtx, *companyID)
	if err == nil {
		err = lookupCtx.Err()
	}
	if err != nil {
		return nil, err
	}
	findings, err := s.store.CompanyResearchFindings(lookupCtx, *companyID, maxDraftCompanyFindings, 0)
	if err == nil {
		err = lookupCtx.Err()
	}
	if err != nil {
		return nil, err
	}
	if findings == nil {
		findings = []SavedCompanyResearchFinding{}
	}
	return &CompanyDraftContext{
		CompanyID:  company.CompanyID,
		Name:       company.Name,
		WebsiteURL: company.WebsiteURL,
		Sector:     company.Sector,
		Summary:    company.Summary,
		Findings:   findings,
	}, nil
}
