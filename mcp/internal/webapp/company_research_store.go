package webapp

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

func (s PostgresStore) SaveCompanyResearch(
	ctx context.Context,
	companyID string,
	input SaveCompanyResearchInput,
) ([]SavedCompanyResearchFinding, error) {
	accountID, err := contextAccountID(ctx)
	if err != nil {
		return nil, err
	}
	if !uuidPattern.MatchString(companyID) {
		return nil, errors.New("company ID must be a valid UUID")
	}
	if err := validateSaveCompanyResearchInput(input); err != nil {
		return nil, err
	}

	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if err := tx.QueryRow(ctx, `
		SELECT account_id::text FROM accounts
		WHERE account_id=$1 AND NOT legacy_reserved AND deletion_requested_at IS NULL
		FOR SHARE`, accountID).Scan(&accountID); err != nil {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `
		SELECT company_id::text FROM companies
		WHERE account_id=$1 AND company_id=$2
		FOR UPDATE`, accountID, companyID).Scan(&companyID); err != nil {
		return nil, err
	}

	saved := make([]SavedCompanyResearchFinding, 0, len(input.Findings))
	for _, finding := range input.Findings {
		args := []any{
			accountID, companyID, finding.Field, finding.Value,
			finding.SourceURL, finding.Evidence, input.RetrievedAt,
		}
		var result SavedCompanyResearchFinding
		err := tx.QueryRow(ctx, `
			SELECT finding_id::text, company_id::text, field, value,
				source_url, evidence, retrieved_at, created_at
			FROM company_research_findings
			WHERE account_id=$1 AND company_id=$2 AND field=$3 AND value=$4
				AND source_url=$5 AND evidence=$6 AND retrieved_at=$7`, args...,
		).Scan(
			&result.FindingID, &result.CompanyID, &result.Field, &result.Value,
			&result.SourceURL, &result.Evidence, &result.RetrievedAt, &result.CreatedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			err = tx.QueryRow(ctx, `
				INSERT INTO company_research_findings (
					account_id, company_id, field, value, source_url, evidence, retrieved_at
				)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
				RETURNING finding_id::text, company_id::text, field, value,
					source_url, evidence, retrieved_at, created_at`, args...,
			).Scan(
				&result.FindingID, &result.CompanyID, &result.Field, &result.Value,
				&result.SourceURL, &result.Evidence, &result.RetrievedAt, &result.CreatedAt,
			)
		}
		if err != nil {
			return nil, err
		}
		saved = append(saved, result)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return saved, nil
}

func (s PostgresStore) CompanyResearchFindings(
	ctx context.Context,
	companyID string,
	limit, offset int,
) ([]SavedCompanyResearchFinding, error) {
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
		SELECT f.finding_id::text, f.company_id::text, f.field, f.value,
			f.source_url, f.evidence, f.retrieved_at, f.created_at
		FROM company_research_findings f
		JOIN accounts a ON a.account_id=f.account_id
		WHERE f.account_id=$1 AND f.company_id=$2
			AND NOT a.legacy_reserved AND a.deletion_requested_at IS NULL
		ORDER BY f.created_at DESC, f.finding_id DESC
		LIMIT $3 OFFSET $4`, accountID, companyID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, pgx.RowToStructByName[SavedCompanyResearchFinding])
}

func (s PostgresStore) DeleteCompanyResearchFinding(
	ctx context.Context,
	companyID, findingID string,
) error {
	accountID, err := contextAccountID(ctx)
	if err != nil {
		return err
	}
	if !uuidPattern.MatchString(companyID) {
		return errors.New("company ID must be a valid UUID")
	}
	if !uuidPattern.MatchString(findingID) {
		return errors.New("finding ID must be a valid UUID")
	}
	result, err := s.Pool.Exec(ctx, `
		DELETE FROM company_research_findings AS f
		USING accounts AS a
		WHERE f.account_id=$1 AND f.company_id=$2 AND f.finding_id=$3
			AND a.account_id=f.account_id
			AND NOT a.legacy_reserved AND a.deletion_requested_at IS NULL`, accountID, companyID, findingID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
