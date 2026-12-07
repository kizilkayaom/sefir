package webapp

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSaveCompanyResearchRejectsInvalidRequests(t *testing.T) {
	store := PostgresStore{}
	ctx := context.Background()
	accountCtx := withAccount(ctx, Account{ID: testID})
	for _, test := range []struct {
		name      string
		ctx       context.Context
		companyID string
		change    func(*SaveCompanyResearchInput)
	}{
		{name: "missing account", ctx: ctx, companyID: testID},
		{name: "invalid account ID", ctx: withAccount(ctx, Account{ID: "not-a-uuid"}), companyID: testID},
		{name: "missing company ID", ctx: accountCtx},
		{name: "invalid company ID", ctx: accountCtx, companyID: "not-a-uuid"},
		{
			name: "missing retrieval time", ctx: accountCtx, companyID: testID,
			change: func(input *SaveCompanyResearchInput) { input.RetrievedAt = time.Time{} },
		},
		{
			name: "missing findings", ctx: accountCtx, companyID: testID,
			change: func(input *SaveCompanyResearchInput) { input.Findings = nil },
		},
		{
			name: "invalid later finding", ctx: accountCtx, companyID: testID,
			change: func(input *SaveCompanyResearchInput) {
				finding := input.Findings[0]
				finding.Value = ""
				input.Findings = append(input.Findings, finding)
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := SaveCompanyResearchInput{
				RetrievedAt: time.Date(2026, 12, 8, 12, 30, 45, 123456000, time.UTC),
				Findings: []CompanyResearchFinding{{
					Field: "product", Value: "Developer tools",
					SourceURL: "https://company.example/about", Evidence: "We build developer tools.",
				}},
			}
			if test.change != nil {
				test.change(&input)
			}
			saved, err := store.SaveCompanyResearch(test.ctx, test.companyID, input)
			if err == nil || saved != nil {
				t.Fatalf("invalid request returned findings=%+v error=%v", saved, err)
			}
		})
	}
}

func TestPostgresSaveCompanyResearch(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
		"CREATE TEMP TABLE company_research_findings (LIKE public.company_research_findings INCLUDING ALL)",
		"ALTER TABLE pg_temp.company_research_findings ADD FOREIGN KEY (account_id, company_id) REFERENCES pg_temp.companies(account_id, company_id) ON DELETE CASCADE",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	var accountID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO accounts (username) VALUES ('research-owner')
		RETURNING account_id::text`,
	).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	accountCtx := withAccount(ctx, Account{ID: accountID})
	store := PostgresStore{Pool: pool}
	company, err := store.CreateCompany(accountCtx, CompanyInput{
		Name:       "Example Tools",
		WebsiteURL: "https://company.example/",
	})
	if err != nil {
		t.Fatal(err)
	}
	const sourceURL = "https://company.example/about"
	input := SaveCompanyResearchInput{
		RetrievedAt: time.Date(2026, 12, 8, 12, 30, 45, 123456000, time.UTC),
		Findings: []CompanyResearchFinding{
			{Field: "sector", Value: " Developer tools ", SourceURL: sourceURL, Evidence: " We build developer tools. "},
			{Field: "product", Value: "İstanbul developer toolkit", SourceURL: sourceURL, Evidence: "İstanbul toolkit\nfor developers."},
			{Field: "summary", Value: "\nTools built in İstanbul.\u00a0", SourceURL: sourceURL, Evidence: "\tBuilt in İstanbul. "},
			{Field: "contact_email", Value: "hello@company.example", SourceURL: sourceURL, Evidence: " Contact <hello@company.example>. "},
		},
	}
	var first []SavedCompanyResearchFinding
	for attempt := 1; attempt <= 2; attempt++ {
		saved, err := store.SaveCompanyResearch(accountCtx, company.CompanyID, input)
		if err != nil {
			t.Fatalf("save attempt %d: %v", attempt, err)
		}
		if len(saved) != len(input.Findings) {
			t.Fatalf("save attempt %d returned %d findings, want %d", attempt, len(saved), len(input.Findings))
		}
		seen := make(map[string]bool)
		for i, finding := range saved {
			if !uuidPattern.MatchString(finding.FindingID) || seen[finding.FindingID] {
				t.Fatalf("save attempt %d returned an invalid or duplicate finding ID: %q", attempt, finding.FindingID)
			}
			seen[finding.FindingID] = true

			var owner string
			var stored SavedCompanyResearchFinding
			if err := pool.QueryRow(ctx, `
				SELECT account_id::text, finding_id::text, company_id::text, field, value,
					source_url, evidence, retrieved_at, created_at
				FROM pg_temp.company_research_findings WHERE finding_id=$1`, finding.FindingID,
			).Scan(
				&owner, &stored.FindingID, &stored.CompanyID, &stored.Field, &stored.Value,
				&stored.SourceURL, &stored.Evidence, &stored.RetrievedAt, &stored.CreatedAt,
			); err != nil {
				t.Fatalf("read committed finding on attempt %d: %v", attempt, err)
			}
			if owner != accountID || stored.FindingID != finding.FindingID || !stored.CreatedAt.Equal(finding.CreatedAt) {
				t.Fatalf("stored finding ownership or metadata differs on attempt %d: owner=%s finding=%+v", attempt, owner, stored)
			}
			for _, result := range []struct {
				name    string
				finding SavedCompanyResearchFinding
			}{
				{name: "returned", finding: finding},
				{name: "stored", finding: stored},
			} {
				got := result.finding
				want := input.Findings[i]
				if got.CompanyID != company.CompanyID || got.Field != want.Field || got.Value != want.Value ||
					got.SourceURL != want.SourceURL || got.Evidence != want.Evidence ||
					!got.RetrievedAt.Equal(input.RetrievedAt) || got.CreatedAt.IsZero() {
					t.Fatalf("%s finding %d differs from input on attempt %d: %+v", result.name, i, attempt, got)
				}
			}
			if attempt == 2 && (finding.FindingID != first[i].FindingID || !finding.CreatedAt.Equal(first[i].CreatedAt)) {
				t.Fatalf("repeated save replaced finding %d: first=%+v repeated=%+v", i, first[i], finding)
			}
		}
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.company_research_findings").Scan(&count); err != nil || count != 4 {
			t.Fatalf("expected four committed findings after attempt %d: count=%d error=%v", attempt, count, err)
		}
		if attempt == 1 {
			first = saved
		}
	}
}

func TestPostgresSaveCompanyResearchAccountIsolation(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
		"CREATE TEMP TABLE company_research_findings (LIKE public.company_research_findings INCLUDING ALL)",
		"ALTER TABLE pg_temp.company_research_findings ADD FOREIGN KEY (account_id, company_id) REFERENCES pg_temp.companies(account_id, company_id) ON DELETE CASCADE",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	ids := make(map[string]string)
	companies := make(map[string]string)
	for _, name := range []string{"owner", "other", "reserved", "deleting"} {
		var accountID string
		if err := pool.QueryRow(ctx, `
			INSERT INTO accounts (username, legacy_reserved, deletion_requested_at)
			VALUES ($1, $2, CASE WHEN $3::boolean THEN now() ELSE NULL END)
			RETURNING account_id::text`, name, name == "reserved", name == "deleting",
		).Scan(&accountID); err != nil {
			t.Fatal(err)
		}
		ids[name] = accountID
		var companyID string
		if err := pool.QueryRow(ctx, `
			INSERT INTO companies (account_id, name)
			VALUES ($1, $2) RETURNING company_id::text`, accountID, name+" company",
		).Scan(&companyID); err != nil {
			t.Fatal(err)
		}
		companies[name] = companyID
	}
	ids["missing"] = testID
	contexts := make(map[string]context.Context)
	for name, accountID := range ids {
		contexts[name] = withAccount(ctx, Account{ID: accountID})
	}
	store := PostgresStore{Pool: pool}
	input := SaveCompanyResearchInput{
		RetrievedAt: time.Date(2026, 12, 8, 12, 30, 45, 123456000, time.UTC),
		Findings: []CompanyResearchFinding{{
			Field: "summary", Value: " Tools built in İstanbul. ",
			SourceURL: "https://company.example/about", Evidence: "\tWe build tools in İstanbul.\n",
		}},
	}
	original, err := store.SaveCompanyResearch(contexts["owner"], companies["owner"], input)
	if err != nil || len(original) != 1 {
		t.Fatalf("save owner finding: findings=%+v error=%v", original, err)
	}
	want := original[0]
	for _, test := range []struct {
		name            string
		account         string
		companyID       string
		requestDeletion bool
	}{
		{name: "owner cannot save to other company", account: "owner", companyID: companies["other"]},
		{name: "other cannot save to owner company", account: "other", companyID: companies["owner"]},
		{name: "missing company", account: "owner", companyID: testID},
		{name: "missing account", account: "missing", companyID: companies["owner"]},
		{name: "reserved account", account: "reserved", companyID: companies["reserved"]},
		{name: "deleting account", account: "deleting", companyID: companies["deleting"]},
		{
			name: "stale owner context after deletion request", account: "owner",
			companyID: companies["owner"], requestDeletion: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.requestDeletion {
				if err := (PostgresAccounts{Pool: pool}).RequestDeletion(ctx, ids[test.account]); err != nil {
					t.Fatal(err)
				}
			}
			saved, err := store.SaveCompanyResearch(contexts[test.account], test.companyID, input)
			if !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("save error = %v, want pgx.ErrNoRows", err)
			}
			if saved != nil {
				t.Fatalf("rejected save returned findings: %+v", saved)
			}
			var count int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.company_research_findings").Scan(&count); err != nil || count != 1 {
				t.Fatalf("rejected save changed the finding count or left a transaction open: count=%d error=%v", count, err)
			}
			var owner string
			var stored SavedCompanyResearchFinding
			if err := pool.QueryRow(ctx, `
				SELECT account_id::text, finding_id::text, company_id::text, field, value,
					source_url, evidence, retrieved_at, created_at
				FROM pg_temp.company_research_findings WHERE finding_id=$1`, want.FindingID,
			).Scan(
				&owner, &stored.FindingID, &stored.CompanyID, &stored.Field, &stored.Value,
				&stored.SourceURL, &stored.Evidence, &stored.RetrievedAt, &stored.CreatedAt,
			); err != nil {
				t.Fatalf("read finding after rejected save: %v", err)
			}
			if owner != ids["owner"] || stored.FindingID != want.FindingID || stored.CompanyID != want.CompanyID ||
				stored.Field != want.Field || stored.Value != want.Value || stored.SourceURL != want.SourceURL ||
				stored.Evidence != want.Evidence || !stored.RetrievedAt.Equal(want.RetrievedAt) || !stored.CreatedAt.Equal(want.CreatedAt) {
				t.Fatalf("rejected save changed the owner finding: owner=%s finding=%+v", owner, stored)
			}
		})
	}
}

func TestPostgresSaveCompanyResearchRollsBack(t *testing.T) {
	for _, test := range []struct {
		name       string
		constraint string
		definition string
		code       string
	}{
		{
			name: "later insert fails", constraint: "reject_research_insert",
			definition: "CHECK (value <> 'Blocked tools')", code: "23514",
		},
		{
			name: "commit fails", constraint: "reject_research_commit",
			definition: "UNIQUE (company_id, source_url) DEFERRABLE INITIALLY DEFERRED", code: "23505",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			pool := accountTestPool(t)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			for _, query := range []string{
				"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
				"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
				"CREATE TEMP TABLE company_research_findings (LIKE public.company_research_findings INCLUDING ALL)",
				"ALTER TABLE pg_temp.company_research_findings ADD FOREIGN KEY (account_id, company_id) REFERENCES pg_temp.companies(account_id, company_id) ON DELETE CASCADE",
			} {
				if _, err := pool.Exec(ctx, query); err != nil {
					t.Fatal(err)
				}
			}
			var accountID string
			if err := pool.QueryRow(ctx, `
				INSERT INTO accounts (username) VALUES ('research-owner')
				RETURNING account_id::text`).Scan(&accountID); err != nil {
				t.Fatal(err)
			}
			accountCtx := withAccount(ctx, Account{ID: accountID})
			store := PostgresStore{Pool: pool}
			company, err := store.CreateCompany(accountCtx, CompanyInput{Name: "Example Tools"})
			if err != nil {
				t.Fatal(err)
			}
			const sourceURL = "https://company.example/about"
			input := SaveCompanyResearchInput{
				RetrievedAt: time.Date(2026, 12, 8, 12, 30, 45, 123456000, time.UTC),
				Findings: []CompanyResearchFinding{{
					Field: "summary", Value: " Tools built in İstanbul. ",
					SourceURL: sourceURL, Evidence: "\tWe build tools in İstanbul.\n",
				}},
			}
			original, err := store.SaveCompanyResearch(accountCtx, company.CompanyID, input)
			if err != nil || len(original) != 1 {
				t.Fatalf("save original finding: findings=%+v error=%v", original, err)
			}
			want := original[0]
			constraint := pgx.Identifier{test.constraint}.Sanitize()
			if _, err := pool.Exec(ctx, "ALTER TABLE pg_temp.company_research_findings ADD CONSTRAINT "+constraint+" "+test.definition); err != nil {
				t.Fatal(err)
			}
			input.Findings = append(input.Findings,
				CompanyResearchFinding{Field: "product", Value: "Developer tools", SourceURL: sourceURL, Evidence: "We build developer tools."},
				CompanyResearchFinding{Field: "product", Value: "Blocked tools", SourceURL: sourceURL, Evidence: "We build tools."},
			)
			if err := validateSaveCompanyResearchInput(input); err != nil {
				t.Fatalf("failure fixture must pass input validation: %v", err)
			}
			saved, err := store.SaveCompanyResearch(accountCtx, company.CompanyID, input)
			var databaseError *pgconn.PgError
			if !errors.As(err, &databaseError) || databaseError.Code != test.code || databaseError.ConstraintName != test.constraint {
				t.Fatalf("save error = %v, want constraint %s with code %s", err, test.constraint, test.code)
			}
			if saved != nil {
				t.Fatalf("failed transaction returned findings: %+v", saved)
			}
			var count int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.company_research_findings").Scan(&count); err != nil || count != 1 {
				t.Fatalf("failed transaction left partial findings or held the connection: count=%d error=%v", count, err)
			}
			var owner string
			var stored SavedCompanyResearchFinding
			if err := pool.QueryRow(ctx, `
				SELECT account_id::text, finding_id::text, company_id::text, field, value,
					source_url, evidence, retrieved_at, created_at
				FROM pg_temp.company_research_findings WHERE finding_id=$1`, want.FindingID,
			).Scan(
				&owner, &stored.FindingID, &stored.CompanyID, &stored.Field, &stored.Value,
				&stored.SourceURL, &stored.Evidence, &stored.RetrievedAt, &stored.CreatedAt,
			); err != nil {
				t.Fatalf("read original finding after rollback: %v", err)
			}
			if owner != accountID || stored.FindingID != want.FindingID || stored.CompanyID != want.CompanyID ||
				stored.Field != want.Field || stored.Value != want.Value || stored.SourceURL != want.SourceURL ||
				stored.Evidence != want.Evidence || !stored.RetrievedAt.Equal(want.RetrievedAt) || !stored.CreatedAt.Equal(want.CreatedAt) {
				t.Fatalf("rollback changed the original finding: owner=%s finding=%+v", owner, stored)
			}
			if _, err := pool.Exec(ctx, "ALTER TABLE pg_temp.company_research_findings DROP CONSTRAINT "+constraint); err != nil {
				t.Fatal(err)
			}
			retried, err := store.SaveCompanyResearch(accountCtx, company.CompanyID, input)
			if err != nil || len(retried) != len(input.Findings) {
				t.Fatalf("save after rollback failed: findings=%+v error=%v", retried, err)
			}
			if retried[0].FindingID != want.FindingID || !retried[0].CreatedAt.Equal(want.CreatedAt) {
				t.Fatalf("retry replaced the original finding: %+v", retried[0])
			}
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.company_research_findings").Scan(&count); err != nil || count != 3 {
				t.Fatalf("retry did not commit exactly three findings: count=%d error=%v", count, err)
			}
		})
	}
}

func TestPostgresSaveCompanyResearchConcurrentSaves(t *testing.T) {
	admin := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	schema := fmt.Sprintf("research_save_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	for _, query := range []string{
		"CREATE TABLE " + quoted + ".accounts (LIKE public.accounts INCLUDING ALL)",
		"CREATE TABLE " + quoted + ".companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE " + quoted + ".companies ADD FOREIGN KEY (account_id) REFERENCES " + quoted + ".accounts(account_id) ON DELETE CASCADE",
		"CREATE TABLE " + quoted + ".company_research_findings (LIKE public.company_research_findings INCLUDING ALL)",
		"ALTER TABLE " + quoted + ".company_research_findings ADD FOREIGN KEY (account_id, company_id) REFERENCES " + quoted + ".companies(account_id, company_id) ON DELETE CASCADE",
	} {
		if _, err := admin.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	config := admin.Config()
	config.MaxConns = 3
	config.ConnConfig.RuntimeParams["search_path"] = schema
	config.ConnConfig.RuntimeParams["application_name"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var accountID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO accounts (username) VALUES ('research-owner')
		RETURNING account_id::text`).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	store := PostgresStore{Pool: pool}
	for _, test := range []struct {
		name    string
		reverse bool
	}{
		{name: "same batch"},
		{name: "reversed batch", reverse: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			accountCtx := withAccount(ctx, Account{ID: accountID})
			company, err := store.CreateCompany(accountCtx, CompanyInput{Name: test.name})
			if err != nil {
				t.Fatal(err)
			}
			input := SaveCompanyResearchInput{
				RetrievedAt: time.Date(2026, 12, 8, 12, 30, 45, 123456000, time.UTC),
				Findings: []CompanyResearchFinding{
					{Field: "product", Value: "Developer tools", SourceURL: "https://company.example/about", Evidence: "We build developer tools."},
					{Field: "summary", Value: "Tools built in İstanbul.", SourceURL: "https://company.example/about", Evidence: "Built in İstanbul."},
				},
			}
			second := input
			if test.reverse {
				second.Findings = []CompanyResearchFinding{input.Findings[1], input.Findings[0]}
			}
			blocker, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer blocker.Rollback(ctx)
			if _, err := blocker.Exec(ctx, "SELECT company_id FROM companies WHERE company_id=$1 FOR UPDATE", company.CompanyID); err != nil {
				t.Fatal(err)
			}
			type result struct {
				index int
				saved []SavedCompanyResearchFinding
				err   error
			}
			inputs := []SaveCompanyResearchInput{input, second}
			results := make(chan result, len(inputs))
			for i, request := range inputs {
				go func() {
					saved, err := store.SaveCompanyResearch(accountCtx, company.CompanyID, request)
					results <- result{index: i, saved: saved, err: err}
				}()
			}
			waiting, stopWaiting := context.WithTimeout(ctx, 5*time.Second)
			defer stopWaiting()
			ticker := time.NewTicker(10 * time.Millisecond)
			defer ticker.Stop()
			for {
				var blocked int
				if err := admin.QueryRow(waiting, `
					SELECT count(*) FROM pg_stat_activity
					WHERE datname=current_database() AND application_name=$1
						AND wait_event_type='Lock'`, schema).Scan(&blocked); err != nil {
					t.Fatalf("wait for concurrent database requests: %v", err)
				}
				if blocked == len(inputs) {
					break
				}
				select {
				case early := <-results:
					t.Fatalf("save %d finished before the company lock was released: findings=%+v error=%v", early.index, early.saved, early.err)
				case <-waiting.Done():
					t.Fatalf("expected two concurrent database requests waiting on locks, got %d", blocked)
				case <-ticker.C:
				}
			}
			if err := blocker.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			completed := make([][]SavedCompanyResearchFinding, len(inputs))
			for range inputs {
				select {
				case result := <-results:
					if result.err != nil || len(result.saved) != len(input.Findings) {
						t.Fatalf("concurrent save %d: findings=%+v error=%v", result.index, result.saved, result.err)
					}
					completed[result.index] = result.saved
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			byField := make(map[string]SavedCompanyResearchFinding)
			ids := make(map[string]bool)
			for i, saved := range completed {
				for j, finding := range saved {
					want := inputs[i].Findings[j]
					if !uuidPattern.MatchString(finding.FindingID) || finding.CompanyID != company.CompanyID ||
						finding.Field != want.Field || finding.Value != want.Value || finding.SourceURL != want.SourceURL ||
						finding.Evidence != want.Evidence || !finding.RetrievedAt.Equal(input.RetrievedAt) || finding.CreatedAt.IsZero() {
						t.Fatalf("concurrent save %d returned unexpected finding %d: %+v", i, j, finding)
					}
					if i == 0 {
						if ids[finding.FindingID] {
							t.Fatalf("different findings shared an ID: %s", finding.FindingID)
						}
						ids[finding.FindingID] = true
						byField[finding.Field] = finding
					} else {
						first := byField[finding.Field]
						if finding.FindingID != first.FindingID || !finding.CreatedAt.Equal(first.CreatedAt) {
							t.Fatalf("concurrent saves created separate rows: first=%+v second=%+v", first, finding)
						}
					}
				}
			}
			var count int
			if err := pool.QueryRow(ctx, `
				SELECT count(*) FROM company_research_findings
				WHERE account_id=$1 AND company_id=$2`, accountID, company.CompanyID,
			).Scan(&count); err != nil || count != len(input.Findings) {
				t.Fatalf("concurrent saves did not commit exactly two findings: count=%d error=%v", count, err)
			}
		})
	}
}
