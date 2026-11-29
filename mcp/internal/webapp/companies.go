package webapp

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type Company struct {
	CompanyID    string    `json:"company_id"`
	Name         string    `json:"name"`
	WebsiteURL   *string   `json:"website_url"`
	ContactEmail *string   `json:"contact_email"`
	Sector       *string   `json:"sector"`
	Summary      *string   `json:"summary"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type CompanyInput struct {
	Name         string `json:"name"`
	WebsiteURL   string `json:"website_url"`
	ContactEmail string `json:"contact_email"`
	Sector       string `json:"sector"`
	Summary      string `json:"summary"`
}

func (s PostgresStore) CreateCompany(
	ctx context.Context,
	input CompanyInput,
) (Company, error) {
	accountID, err := contextAccountID(ctx)
	if err != nil {
		return Company{}, err
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return Company{}, err
	}
	defer tx.Rollback(ctx)

	if err := tx.QueryRow(ctx, `
		SELECT account_id::text FROM accounts
		WHERE account_id=$1 AND NOT legacy_reserved AND deletion_requested_at IS NULL
		FOR SHARE`, accountID).Scan(&accountID); err != nil {
		return Company{}, err
	}

	var saved Company
	err = tx.QueryRow(ctx, `
		INSERT INTO companies (account_id, name, website_url, contact_email, sector, summary)
		VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''))
		RETURNING company_id::text, name, website_url, contact_email, sector, summary, created_at, updated_at`,
		accountID, strings.TrimSpace(input.Name), strings.TrimSpace(input.WebsiteURL),
		strings.TrimSpace(input.ContactEmail), strings.TrimSpace(input.Sector), strings.TrimSpace(input.Summary),
	).Scan(&saved.CompanyID, &saved.Name, &saved.WebsiteURL, &saved.ContactEmail,
		&saved.Sector, &saved.Summary, &saved.CreatedAt, &saved.UpdatedAt)
	if err != nil {
		return Company{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Company{}, err
	}
	return saved, nil
}
