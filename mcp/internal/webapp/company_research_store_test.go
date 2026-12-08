package webapp

import (
	"context"
	"errors"
	"fmt"
	"reflect"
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

func TestDeleteCompanyResearchFindingRejectsInvalidRequests(t *testing.T) {
	store := PostgresStore{}
	ctx := context.Background()
	accountCtx := withAccount(ctx, Account{ID: testID})
	for _, test := range []struct {
		name string
		ctx  context.Context
	}{
		{name: "missing account", ctx: ctx},
		{name: "invalid account ID", ctx: withAccount(ctx, Account{ID: "not-a-uuid"})},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := store.DeleteCompanyResearchFinding(test.ctx, testID, testID); err == nil {
				t.Fatal("invalid account reached deletion")
			}
		})
	}
	for _, test := range []struct{ name, id string }{
		{"empty", ""}, {"malformed", "not-a-uuid"}, {"leading whitespace", " " + testID},
		{"trailing whitespace", testID + " "}, {"extra characters", testID + "extra"}, {"NUL", testID + "\x00"},
	} {
		t.Run("company ID/"+test.name, func(t *testing.T) {
			if err := store.DeleteCompanyResearchFinding(accountCtx, test.id, testID); err == nil {
				t.Fatal("invalid company ID reached deletion")
			}
		})
		t.Run("finding ID/"+test.name, func(t *testing.T) {
			if err := store.DeleteCompanyResearchFinding(accountCtx, testID, test.id); err == nil {
				t.Fatal("invalid finding ID reached deletion")
			}
		})
	}
}

func TestPostgresDeleteCompanyResearchFinding(t *testing.T) {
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
	accounts := make(map[string]string)
	for _, name := range []string{"owner", "other"} {
		var accountID string
		if err := pool.QueryRow(ctx, `
			INSERT INTO accounts (username) VALUES ($1)
			RETURNING account_id::text`, name).Scan(&accountID); err != nil {
			t.Fatal(err)
		}
		accounts[name] = accountID
	}
	store := PostgresStore{Pool: pool}
	companySeeds := []struct{ name, account string }{
		{"primary", "owner"}, {"second", "owner"}, {"other", "other"},
	}
	companies := make(map[string]Company)
	for _, seed := range companySeeds {
		company, err := store.CreateCompany(withAccount(ctx, Account{ID: accounts[seed.account]}), CompanyInput{
			Name: seed.name + " company", WebsiteURL: "https://company.example/" + seed.name,
			ContactEmail: seed.name + "@company.example", Sector: "Developer tools",
			Summary: "Tools built in İstanbul.",
		})
		if err != nil {
			t.Fatal(err)
		}
		companies[seed.name] = company
	}
	seeds := []struct{ name, account, company string }{
		{"target", "owner", "primary"}, {"same company", "owner", "primary"},
		{"different company", "owner", "second"}, {"other account", "other", "other"},
	}
	findings := make(map[string]SavedCompanyResearchFinding)
	for _, seed := range seeds {
		saved, err := store.SaveCompanyResearch(
			withAccount(ctx, Account{ID: accounts[seed.account]}), companies[seed.company].CompanyID,
			SaveCompanyResearchInput{
				RetrievedAt: time.Date(2026, 12, 8, 12, 30, 45, 123456000, time.UTC),
				Findings: []CompanyResearchFinding{{
					Field: "summary", Value: " Tools in İstanbul: " + seed.name + " ",
					SourceURL: "https://company.example/" + seed.company, Evidence: "\tWe build tools in İstanbul.\n",
				}},
			},
		)
		if err != nil || len(saved) != 1 {
			t.Fatalf("seed %s finding: findings=%+v error=%v", seed.name, saved, err)
		}
		findings[seed.name] = saved[0]
	}
	ownerCtx := withAccount(ctx, Account{ID: accounts["owner"]})
	cancelled, stop := context.WithCancel(ownerCtx)
	stop()
	for _, test := range []struct {
		name                 string
		ctx                  context.Context
		companyID, findingID string
		wantErr              error
		deleted              bool
	}{
		{name: "cancelled request", ctx: cancelled, companyID: companies["primary"].CompanyID, findingID: findings["target"].FindingID, wantErr: context.Canceled},
		{name: "missing finding", ctx: ownerCtx, companyID: companies["primary"].CompanyID, findingID: testID, wantErr: pgx.ErrNoRows},
		{name: "missing company", ctx: ownerCtx, companyID: testID, findingID: findings["target"].FindingID, wantErr: pgx.ErrNoRows},
		{name: "delete selected finding", ctx: ownerCtx, companyID: companies["primary"].CompanyID, findingID: findings["target"].FindingID, deleted: true},
		{name: "already deleted", ctx: ownerCtx, companyID: companies["primary"].CompanyID, findingID: findings["target"].FindingID, wantErr: pgx.ErrNoRows, deleted: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := store.DeleteCompanyResearchFinding(test.ctx, test.companyID, test.findingID); !errors.Is(err, test.wantErr) {
				t.Fatalf("delete error = %v, want %v", err, test.wantErr)
			}
			wantCount := len(findings)
			if test.deleted {
				wantCount--
			}
			var count int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.company_research_findings").Scan(&count); err != nil || count != wantCount {
				t.Fatalf("remaining findings = %d, want %d: %v", count, wantCount, err)
			}
			for _, seed := range seeds {
				want := findings[seed.name]
				var owner string
				var stored SavedCompanyResearchFinding
				err := pool.QueryRow(ctx, `
					SELECT account_id::text, finding_id::text, company_id::text, field, value,
						source_url, evidence, retrieved_at, created_at
					FROM pg_temp.company_research_findings WHERE finding_id=$1`, want.FindingID,
				).Scan(
					&owner, &stored.FindingID, &stored.CompanyID, &stored.Field, &stored.Value,
					&stored.SourceURL, &stored.Evidence, &stored.RetrievedAt, &stored.CreatedAt,
				)
				if seed.name == "target" && test.deleted {
					if !errors.Is(err, pgx.ErrNoRows) {
						t.Fatalf("deleted finding lookup error = %v, want pgx.ErrNoRows", err)
					}
					continue
				}
				if err != nil {
					t.Fatalf("read remaining %s finding: %v", seed.name, err)
				}
				if owner != accounts[seed.account] || stored.FindingID != want.FindingID || stored.CompanyID != want.CompanyID ||
					stored.Field != want.Field || stored.Value != want.Value || stored.SourceURL != want.SourceURL ||
					stored.Evidence != want.Evidence || !stored.RetrievedAt.Equal(want.RetrievedAt) || !stored.CreatedAt.Equal(want.CreatedAt) {
					t.Fatalf("remaining %s finding changed: owner=%s finding=%+v", seed.name, owner, stored)
				}
			}
			for _, seed := range companySeeds {
				want := companies[seed.name]
				got, err := store.Company(withAccount(ctx, Account{ID: accounts[seed.account]}), want.CompanyID)
				if err != nil {
					t.Fatalf("read company after finding deletion: %v", err)
				}
				if !got.CreatedAt.Equal(want.CreatedAt) || !got.UpdatedAt.Equal(want.UpdatedAt) {
					t.Fatalf("finding deletion changed company timestamps: %+v", got)
				}
				got.CreatedAt, got.UpdatedAt = want.CreatedAt, want.UpdatedAt
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("finding deletion changed company: got=%+v want=%+v", got, want)
				}
			}
		})
	}
}

func TestPostgresDeleteCompanyResearchFindingAccountIsolation(t *testing.T) {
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
	accounts := make(map[string]string)
	for _, name := range []string{"owner", "other", "reserved", "deleting"} {
		var accountID string
		if err := pool.QueryRow(ctx, `
			INSERT INTO accounts (username, legacy_reserved, deletion_requested_at)
			VALUES ($1, $2, CASE WHEN $3::boolean THEN now() ELSE NULL END)
			RETURNING account_id::text`, name, name == "reserved", name == "deleting").Scan(&accountID); err != nil {
			t.Fatal(err)
		}
		accounts[name] = accountID
	}
	seeds := []struct{ name, account string }{
		{"primary", "owner"}, {"second", "owner"}, {"other", "other"},
		{"reserved", "reserved"}, {"deleting", "deleting"},
	}
	companies := make(map[string]string)
	findings := make(map[string]SavedCompanyResearchFinding)
	for i, seed := range seeds {
		var companyID string
		if err := pool.QueryRow(ctx, `
			INSERT INTO companies (account_id, name) VALUES ($1, $2)
			RETURNING company_id::text`, accounts[seed.account], seed.name).Scan(&companyID); err != nil {
			t.Fatal(err)
		}
		companies[seed.name] = companyID
		finding := SavedCompanyResearchFinding{
			CompanyID: companyID, Field: "summary", Value: " Tools in İstanbul: " + seed.name + " ",
			SourceURL: "https://company.example/" + seed.name, Evidence: "\tWe build tools in İstanbul.\n",
			RetrievedAt: time.Date(2026, 12, 8, 9, 0, 0, 123456000, time.UTC),
			CreatedAt:   time.Date(2026, 12, 8, 12, i, 0, 123456000, time.UTC),
		}
		if err := pool.QueryRow(ctx, `
			INSERT INTO company_research_findings (
				account_id, company_id, field, value, source_url, evidence, retrieved_at, created_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING finding_id::text`,
			accounts[seed.account], finding.CompanyID, finding.Field, finding.Value,
			finding.SourceURL, finding.Evidence, finding.RetrievedAt, finding.CreatedAt,
		).Scan(&finding.FindingID); err != nil {
			t.Fatal(err)
		}
		findings[seed.name] = finding
	}
	accounts["missing"] = testID
	contexts := make(map[string]context.Context)
	for name, accountID := range accounts {
		contexts[name] = withAccount(ctx, Account{ID: accountID})
	}
	store := PostgresStore{Pool: pool}
	for _, test := range []struct {
		name, account, company, finding string
		requestDeletion                 bool
	}{
		{name: "owner cannot delete other account finding", account: "owner", company: "other", finding: "other"},
		{name: "other cannot delete owner finding", account: "other", company: "primary", finding: "primary"},
		{name: "finding belongs to another owned company", account: "owner", company: "second", finding: "primary"},
		{name: "missing account", account: "missing", company: "primary", finding: "primary"},
		{name: "reserved account", account: "reserved", company: "reserved", finding: "reserved"},
		{name: "deleting account", account: "deleting", company: "deleting", finding: "deleting"},
		{name: "stale owner context after deletion request", account: "owner", company: "primary", finding: "primary", requestDeletion: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.requestDeletion {
				if err := (PostgresAccounts{Pool: pool}).RequestDeletion(ctx, accounts[test.account]); err != nil {
					t.Fatal(err)
				}
			}
			err := store.DeleteCompanyResearchFinding(contexts[test.account], companies[test.company], findings[test.finding].FindingID)
			if !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("delete error = %v, want pgx.ErrNoRows", err)
			}
			var count int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.company_research_findings").Scan(&count); err != nil || count != len(findings) {
				t.Fatalf("rejected deletion changed finding count: count=%d want=%d error=%v", count, len(findings), err)
			}
			for _, seed := range seeds {
				want := findings[seed.name]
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
					t.Fatalf("read finding after rejected deletion: %v", err)
				}
				if owner != accounts[seed.account] || stored.FindingID != want.FindingID || stored.CompanyID != want.CompanyID ||
					stored.Field != want.Field || stored.Value != want.Value || stored.SourceURL != want.SourceURL ||
					stored.Evidence != want.Evidence || !stored.RetrievedAt.Equal(want.RetrievedAt) || !stored.CreatedAt.Equal(want.CreatedAt) {
					t.Fatalf("rejected deletion changed %s finding: owner=%s finding=%+v", seed.name, owner, stored)
				}
			}
		})
	}
}

func TestCompanyResearchFindingsRequiresAccount(t *testing.T) {
	store := PostgresStore{}
	for _, ctx := range []context.Context{
		context.Background(),
		withAccount(context.Background(), Account{ID: "not-a-uuid"}),
	} {
		findings, err := store.CompanyResearchFindings(ctx, testID, 25, 0)
		if err == nil || findings != nil {
			t.Fatalf("invalid account returned findings=%+v error=%v", findings, err)
		}
	}
}

func TestCompanyResearchFindingsRejectsInvalidCompanyID(t *testing.T) {
	store := PostgresStore{}
	ctx := withAccount(context.Background(), Account{ID: testID})
	for _, id := range []string{"", "not-a-uuid", " " + testID, testID + " ", testID + "extra", testID + "\x00"} {
		findings, err := store.CompanyResearchFindings(ctx, id, 25, 0)
		if err == nil || findings != nil {
			t.Fatalf("invalid company ID %q returned findings=%+v error=%v", id, findings, err)
		}
	}
}

func TestCompanyResearchFindingsRejectsInvalidPagination(t *testing.T) {
	store := PostgresStore{}
	ctx := withAccount(context.Background(), Account{ID: testID})
	for _, test := range []struct {
		limit  int
		offset int
	}{
		{0, 0}, {-1, 0}, {102, 0}, {1, -1}, {1, 1_000_001},
	} {
		findings, err := store.CompanyResearchFindings(ctx, testID, test.limit, test.offset)
		if err == nil || findings != nil {
			t.Fatalf("invalid limit=%d offset=%d returned findings=%+v error=%v", test.limit, test.offset, findings, err)
		}
	}
}

func TestPostgresCompanyResearchFindings(t *testing.T) {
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
	accounts := make(map[string]string)
	for _, name := range []string{"owner", "other", "reserved", "deleting"} {
		var accountID string
		if err := pool.QueryRow(ctx, `
			INSERT INTO accounts (username, legacy_reserved, deletion_requested_at)
			VALUES ($1, $2, CASE WHEN $3::boolean THEN now() ELSE NULL END)
			RETURNING account_id::text`, name, name == "reserved", name == "deleting").Scan(&accountID); err != nil {
			t.Fatal(err)
		}
		accounts[name] = accountID
	}
	companies := make(map[string]string)
	for _, seed := range []struct{ name, account string }{
		{"primary", "owner"}, {"second", "owner"}, {"empty", "owner"}, {"other", "other"},
		{"reserved", "reserved"}, {"deleting", "deleting"},
	} {
		var companyID string
		if err := pool.QueryRow(ctx, `
			INSERT INTO companies (account_id, name) VALUES ($1, $2)
			RETURNING company_id::text`, accounts[seed.account], seed.name).Scan(&companyID); err != nil {
			t.Fatal(err)
		}
		companies[seed.name] = companyID
	}
	created := time.Date(2026, 12, 8, 9, 0, 0, 123456000, time.UTC)
	want := make(map[string]SavedCompanyResearchFinding)
	for i, seed := range []struct {
		name, account, company, id, field string
		createdAt                         time.Time
	}{
		{"second", "owner", "primary", "10000000-0000-4000-8000-000000000001", "product", created},
		{"old", "owner", "primary", "f0000000-0000-4000-8000-000000000001", "sector", created.Add(-time.Hour)},
		{"first", "owner", "primary", "20000000-0000-4000-8000-000000000001", "summary", created},
		{"different company", "owner", "second", "30000000-0000-4000-8000-000000000001", "contact_email", created.Add(time.Hour)},
		{"other", "other", "other", "40000000-0000-4000-8000-000000000001", "product", created.Add(time.Hour)},
		{"reserved", "reserved", "reserved", "50000000-0000-4000-8000-000000000001", "product", created},
		{"deleting", "deleting", "deleting", "60000000-0000-4000-8000-000000000001", "product", created},
	} {
		finding := SavedCompanyResearchFinding{
			FindingID: seed.id, CompanyID: companies[seed.company], Field: seed.field,
			Value:       " Tools in İstanbul: " + seed.name + " \n",
			SourceURL:   "https://company.example/" + seed.company + "/about",
			Evidence:    " We build tools in İstanbul.\nFinding: " + seed.name + ".\t",
			RetrievedAt: created.Add(-time.Duration(i+2) * time.Hour),
			CreatedAt:   seed.createdAt,
		}
		if seed.field == "contact_email" {
			finding.Value = "hello@company.example"
			finding.Evidence = " Contact <hello@company.example>. "
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO company_research_findings (
				finding_id, account_id, company_id, field, value, source_url,
				evidence, retrieved_at, created_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			finding.FindingID, accounts[seed.account], finding.CompanyID, finding.Field,
			finding.Value, finding.SourceURL, finding.Evidence, finding.RetrievedAt, finding.CreatedAt,
		); err != nil {
			t.Fatal(err)
		}
		want[seed.name] = finding
	}
	store := PostgresStore{Pool: pool}
	accounts["missing"], companies["missing"] = testID, testID
	for _, test := range []struct {
		name, account, company string
		limit, offset          int
		want                   []string
		wantErr                error
	}{
		{name: "all company findings", account: "owner", company: "primary", limit: 25, want: []string{"first", "second", "old"}},
		{name: "first page", account: "owner", company: "primary", limit: 2, want: []string{"first", "second"}},
		{name: "next page", account: "owner", company: "primary", limit: 2, offset: 2, want: []string{"old"}},
		{name: "single row", account: "owner", company: "primary", limit: 1, offset: 1, want: []string{"second"}},
		{name: "past last page", account: "owner", company: "primary", limit: 25, offset: 3},
		{name: "maximum offset", account: "owner", company: "primary", limit: 1, offset: 1_000_000},
		{name: "empty company", account: "owner", company: "empty", limit: 25},
		{name: "second company", account: "owner", company: "second", limit: 25, want: []string{"different company"}},
		{name: "other account", account: "other", company: "other", limit: 25, want: []string{"other"}},
		{name: "foreign company", account: "owner", company: "other", limit: 25, wantErr: pgx.ErrNoRows},
		{name: "other cannot read owner company", account: "other", company: "primary", limit: 25, wantErr: pgx.ErrNoRows},
		{name: "foreign empty company", account: "other", company: "empty", limit: 25, wantErr: pgx.ErrNoRows},
		{name: "missing company", account: "owner", company: "missing", limit: 25, wantErr: pgx.ErrNoRows},
		{name: "missing account", account: "missing", company: "primary", limit: 25, wantErr: pgx.ErrNoRows},
		{name: "reserved account", account: "reserved", company: "reserved", limit: 25, wantErr: pgx.ErrNoRows},
		{name: "deleting account", account: "deleting", company: "deleting", limit: 25, wantErr: pgx.ErrNoRows},
	} {
		t.Run(test.name, func(t *testing.T) {
			findings, err := store.CompanyResearchFindings(
				withAccount(ctx, Account{ID: accounts[test.account]}), companies[test.company], test.limit, test.offset,
			)
			if !errors.Is(err, test.wantErr) || len(findings) != len(test.want) {
				t.Fatalf("listed %d findings, want %d: error=%v want=%v", len(findings), len(test.want), err, test.wantErr)
			}
			if test.wantErr != nil && findings != nil {
				t.Fatalf("rejected lookup returned findings: %+v", findings)
			}
			for i, name := range test.want {
				got, expected := findings[i], want[name]
				if got.FindingID != expected.FindingID || got.CompanyID != expected.CompanyID ||
					got.Field != expected.Field || got.Value != expected.Value || got.SourceURL != expected.SourceURL ||
					got.Evidence != expected.Evidence || !got.RetrievedAt.Equal(expected.RetrievedAt) || !got.CreatedAt.Equal(expected.CreatedAt) {
					t.Fatalf("finding %d fields or order changed: got=%+v want=%+v", i, got, expected)
				}
			}
		})
	}
	ownerCtx := withAccount(ctx, Account{ID: accounts["owner"]})
	t.Run("maximum limit includes the extra pagination row", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `
			INSERT INTO company_research_findings (
				finding_id, account_id, company_id, field, value, source_url,
				evidence, retrieved_at, created_at
			)
			SELECT ('80000000-0000-4000-8000-' || lpad(n::text, 12, '0'))::uuid,
				$1::uuid, $2::uuid, 'product', 'Extra ' || n, 'https://company.example/about',
				'We build developer tools.', $3::timestamptz, $4::timestamptz
			FROM generate_series(1, 99) AS n`, accounts["owner"], companies["primary"],
			created.Add(-3*time.Hour), created.Add(-2*time.Hour)); err != nil {
			t.Fatal(err)
		}
		first, err := store.CompanyResearchFindings(ownerCtx, companies["primary"], 101, 0)
		if err != nil || len(first) != 101 {
			t.Fatalf("first page: %d findings, %v", len(first), err)
		}
		last, err := store.CompanyResearchFindings(ownerCtx, companies["primary"], 101, 101)
		if err != nil || len(last) != 1 {
			t.Fatalf("last page: %d findings, %v", len(last), err)
		}
		leading := []string{want["first"].FindingID, want["second"].FindingID, want["old"].FindingID}
		for i, finding := range append(first, last...) {
			var expectedID string
			if i < len(leading) {
				expectedID = leading[i]
			} else {
				expectedID = fmt.Sprintf("80000000-0000-4000-8000-%012d", 102-i)
			}
			if finding.FindingID != expectedID || finding.CompanyID != companies["primary"] {
				t.Fatalf("finding %d was duplicated, skipped, or reordered across pages: got=%+v want=%s", i, finding, expectedID)
			}
		}
	})
	t.Run("deleted company is unavailable", func(t *testing.T) {
		if err := store.DeleteCompany(ownerCtx, companies["primary"]); err != nil {
			t.Fatal(err)
		}
		findings, err := store.CompanyResearchFindings(ownerCtx, companies["primary"], 25, 0)
		if !errors.Is(err, pgx.ErrNoRows) || findings != nil {
			t.Fatalf("deleted company lookup: findings=%+v error=%v", findings, err)
		}
	})
	t.Run("stale account context cannot expose findings", func(t *testing.T) {
		if err := (PostgresAccounts{Pool: pool}).RequestDeletion(ctx, accounts["owner"]); err != nil {
			t.Fatal(err)
		}
		findings, err := store.CompanyResearchFindings(ownerCtx, companies["second"], 25, 0)
		if !errors.Is(err, pgx.ErrNoRows) || findings != nil {
			t.Fatalf("deleting account lookup: findings=%+v error=%v", findings, err)
		}
	})
}
