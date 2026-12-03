package webapp

import (
	"context"
	"errors"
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

func (s PostgresStore) Companies(
	ctx context.Context,
	limit, offset int,
) ([]Company, error) {
	accountID, err := contextAccountID(ctx)
	if err != nil {
		return nil, err
	}
	if limit < 1 || limit > 101 || offset < 0 || offset > 1_000_000 {
		return nil, errors.New("limit must be between 1 and 101 and offset between 0 and 1000000")
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT c.company_id::text, c.name, c.website_url, c.contact_email,
			c.sector, c.summary, c.created_at, c.updated_at
		FROM companies c
		JOIN accounts a ON a.account_id=c.account_id
		WHERE c.account_id=$1
			AND NOT a.legacy_reserved
			AND a.deletion_requested_at IS NULL
		ORDER BY c.created_at DESC, c.company_id DESC
		LIMIT $2 OFFSET $3`, accountID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, pgx.RowToStructByName[Company])
}

func (s PostgresStore) Company(
	ctx context.Context,
	companyID string,
) (Company, error) {
	accountID, err := contextAccountID(ctx)
	if err != nil {
		return Company{}, err
	}

	var company Company
	query := `
		SELECT c.company_id::text, c.name, c.website_url, c.contact_email,
			c.sector, c.summary, c.created_at, c.updated_at
		FROM companies c
		JOIN accounts a ON a.account_id=c.account_id
		WHERE c.account_id=$1 AND c.company_id=$2
			AND NOT a.legacy_reserved AND a.deletion_requested_at IS NULL
	`
	err = s.Pool.QueryRow(ctx, query, accountID, companyID).Scan(
		&company.CompanyID,
		&company.Name,
		&company.WebsiteURL,
		&company.ContactEmail,
		&company.Sector,
		&company.Summary,
		&company.CreatedAt,
		&company.UpdatedAt,
	)
	if err != nil {
		return Company{}, err
	}
	return company, nil
}

func (s PostgresStore) CompanyContacts(
	ctx context.Context,
	companyID string,
	limit, offset int,
) ([]Contact, error) {
	accountID, err := contextAccountID(ctx)
	if err != nil {
		return nil, err
	}
	if !uuidPattern.MatchString(companyID) {
		return nil, errors.New("company ID must be a valid UUID")
	}
	if limit < 1 || limit > 101 || offset < 0 || offset > 1_000_000 {
		return nil, errors.New("limit must be between 1 and 101 and offset between 0 and 1000000")
	}
	if _, err := s.Company(ctx, companyID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT c.id::text, c.name, c.email, c.organization, c.company_id::text,
			c.role, c.context, c.status, c.created_at
		FROM contacts c
		JOIN accounts a ON a.account_id=c.account_id
		WHERE c.account_id=$1 AND c.company_id=$2
			AND NOT a.legacy_reserved AND a.deletion_requested_at IS NULL
		ORDER BY c.created_at DESC, c.id DESC
		LIMIT $3 OFFSET $4`, accountID, companyID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, pgx.RowToStructByName[Contact])
}

func (s PostgresStore) UpdateCompany(
	ctx context.Context,
	companyID string,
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
		UPDATE companies
		SET name = $3,
			website_url = NULLIF($4, ''),
			contact_email = NULLIF($5, ''),
			sector = NULLIF($6, ''),
			summary = NULLIF($7, ''),
			updated_at = now()
		WHERE account_id = $1 AND company_id = $2
		RETURNING company_id::text, name, website_url, contact_email,
			sector, summary, created_at, updated_at`,
		accountID, companyID,
		strings.TrimSpace(input.Name),
		strings.TrimSpace(input.WebsiteURL),
		strings.TrimSpace(input.ContactEmail),
		strings.TrimSpace(input.Sector),
		strings.TrimSpace(input.Summary),
	).Scan(
		&saved.CompanyID,
		&saved.Name,
		&saved.WebsiteURL,
		&saved.ContactEmail,
		&saved.Sector,
		&saved.Summary,
		&saved.CreatedAt,
		&saved.UpdatedAt,
	)
	if err != nil {
		return Company{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Company{}, err
	}
	return saved, nil
}

func (s PostgresStore) DeleteCompany(ctx context.Context, companyID string) error {
	accountID, err := contextAccountID(ctx)
	if err != nil {
		return err
	}
	result, err := s.Pool.Exec(ctx, `
		DELETE FROM companies AS c
		USING accounts AS a
		WHERE c.account_id=$1 AND c.company_id=$2 AND a.account_id=c.account_id
			AND NOT a.legacy_reserved AND a.deletion_requested_at IS NULL`, accountID, companyID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
