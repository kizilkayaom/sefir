package webapp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestCreateCompanyRequiresAccount(t *testing.T) {
	store := PostgresStore{}
	for _, ctx := range []context.Context{
		context.Background(),
		withAccount(context.Background(), Account{ID: "not-a-uuid"}),
	} {
		saved, err := store.CreateCompany(ctx, CompanyInput{Name: "Example company"})
		if err == nil || err.Error() != "authenticated account is required" {
			t.Fatalf("account validation error = %v", err)
		}
		if saved != (Company{}) {
			t.Fatalf("unauthenticated request returned a company: %+v", saved)
		}
	}
}

func TestPostgresCreateCompany(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	ids := make(map[string]string)
	for _, name := range []string{"owner", "other"} {
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO accounts (username) VALUES ($1)
			RETURNING account_id::text`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}

	store := PostgresStore{Pool: pool}
	created := make(map[string]Company)
	for _, test := range []struct {
		account string
		input   CompanyInput
		want    CompanyInput
	}{
		{
			account: "owner",
			input: CompanyInput{
				Name:         " \tExample Systems\u00a0 ",
				WebsiteURL:   " https://example.com/products \n",
				ContactEmail: "\tcontact@example.com ",
				Sector:       " Software tools\u00a0",
				Summary:      "\n Builds developer tools.\nSupports small teams. \t",
			},
			want: CompanyInput{
				Name:         "Example Systems",
				WebsiteURL:   "https://example.com/products",
				ContactEmail: "contact@example.com",
				Sector:       "Software tools",
				Summary:      "Builds developer tools.\nSupports small teams.",
			},
		},
		{
			account: "other",
			input: CompanyInput{
				Name:         " Other company ",
				WebsiteURL:   "",
				ContactEmail: " \t ",
				Sector:       "\u00a0\n",
				Summary:      "",
			},
			want: CompanyInput{Name: "Other company"},
		},
	} {
		accountCtx := withAccount(ctx, Account{ID: ids[test.account]})
		saved, err := store.CreateCompany(accountCtx, test.input)
		if err != nil {
			t.Fatalf("create %s company: %v", test.account, err)
		}
		if !uuidPattern.MatchString(saved.CompanyID) || saved.CreatedAt.IsZero() ||
			!saved.CreatedAt.Equal(saved.UpdatedAt) {
			t.Fatalf("database defaults were not returned: %+v", saved)
		}

		var owner string
		var stored Company
		if err := pool.QueryRow(ctx, `
			SELECT account_id::text, company_id::text, name, website_url, contact_email,
				sector, summary, created_at, updated_at
			FROM pg_temp.companies WHERE company_id=$1`, saved.CompanyID,
		).Scan(&owner, &stored.CompanyID, &stored.Name, &stored.WebsiteURL, &stored.ContactEmail,
			&stored.Sector, &stored.Summary, &stored.CreatedAt, &stored.UpdatedAt); err != nil {
			t.Fatalf("read committed company: %v", err)
		}
		if owner != ids[test.account] || stored.CompanyID != saved.CompanyID ||
			!stored.CreatedAt.Equal(saved.CreatedAt) || !stored.UpdatedAt.Equal(saved.UpdatedAt) {
			t.Fatalf("stored company metadata or ownership changed: %s %+v", owner, stored)
		}
		for _, result := range []struct {
			name    string
			company Company
		}{
			{name: "returned", company: saved},
			{name: "stored", company: stored},
		} {
			if result.company.Name != test.want.Name {
				t.Fatalf("%s company name = %q, want %q", result.name, result.company.Name, test.want.Name)
			}
			for _, field := range []struct {
				name string
				got  *string
				want string
			}{
				{name: "website", got: result.company.WebsiteURL, want: test.want.WebsiteURL},
				{name: "email", got: result.company.ContactEmail, want: test.want.ContactEmail},
				{name: "sector", got: result.company.Sector, want: test.want.Sector},
				{name: "summary", got: result.company.Summary, want: test.want.Summary},
			} {
				if field.want == "" {
					if field.got != nil {
						t.Fatalf("%s company %s should be NULL, got %q", result.name, field.name, *field.got)
					}
				} else if field.got == nil || *field.got != field.want {
					t.Fatalf("%s company %s differs from expected %q", result.name, field.name, field.want)
				}
			}
		}
		created[test.account] = saved
	}
	if created["owner"].CompanyID == created["other"].CompanyID {
		t.Fatal("different accounts shared a company ID")
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.companies").Scan(&count); err != nil || count != 2 {
		t.Fatalf("expected exactly two saved companies: %d %v", count, err)
	}
}

func TestPostgresCreateCompanyRejectsInvalidWrites(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	ids := make(map[string]string)
	for _, account := range []struct {
		name     string
		reserved bool
		deleting bool
	}{
		{name: "owner"},
		{name: "reserved", reserved: true},
		{name: "deleting", deleting: true},
	} {
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO accounts (username, legacy_reserved, deletion_requested_at)
			VALUES ($1, $2, CASE WHEN $3::boolean THEN now() ELSE NULL END)
			RETURNING account_id::text`, account.name, account.reserved, account.deleting).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[account.name] = id
	}

	store := PostgresStore{Pool: pool}
	for _, id := range []string{ids["reserved"], ids["deleting"], testID} {
		saved, err := store.CreateCompany(withAccount(ctx, Account{ID: id}), CompanyInput{Name: "Example company"})
		if !errors.Is(err, pgx.ErrNoRows) || saved != (Company{}) {
			t.Fatalf("ineligible account created a company: %+v %v", saved, err)
		}
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.companies").Scan(&count); err != nil || count != 0 {
			t.Fatalf("rejected account changed stored companies or left a transaction open: %d %v", count, err)
		}
	}

	ownerCtx := withAccount(ctx, Account{ID: ids["owner"]})
	for _, test := range []struct {
		name  string
		input string
	}{
		{name: "empty", input: ""},
		{name: "whitespace", input: " \t\n\u00a0 "},
		{name: "too long", input: strings.Repeat("é", 201)},
	} {
		saved, err := store.CreateCompany(ownerCtx, CompanyInput{Name: test.input})
		var constraint *pgconn.PgError
		if !errors.As(err, &constraint) || constraint.Code != "23514" || saved != (Company{}) {
			t.Fatalf("%s name did not return a constraint error and empty company: %+v %v", test.name, saved, err)
		}
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.companies").Scan(&count); err != nil || count != 0 {
			t.Fatalf("invalid name changed stored companies or left a transaction open: %d %v", count, err)
		}
	}

	name := strings.Repeat("é", 200)
	saved, err := store.CreateCompany(ownerCtx, CompanyInput{Name: name})
	if err != nil || saved.Name != name || !uuidPattern.MatchString(saved.CompanyID) {
		t.Fatalf("valid name at the character limit failed after rollback: %+v %v", saved, err)
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.companies").Scan(&count); err != nil || count != 1 {
		t.Fatalf("expected exactly one company after a successful retry: %d %v", count, err)
	}
}

func TestPostgresCompanyAccountDeletion(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	store := PostgresStore{Pool: pool}
	ids := make(map[string]string)
	created := make(map[string]Company)
	for _, name := range []string{"owner", "other"} {
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO accounts (username) VALUES ($1)
			RETURNING account_id::text`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[name] = id
		saved, err := store.CreateCompany(withAccount(ctx, Account{ID: id}), CompanyInput{
			Name:         name + " company",
			WebsiteURL:   "https://example.com/" + name,
			ContactEmail: name + "@example.com",
			Sector:       "Software",
			Summary:      "Fictional company summary.",
		})
		if err != nil {
			t.Fatalf("create %s company: %v", name, err)
		}
		created[name] = saved
	}

	ownerCtx := withAccount(ctx, Account{ID: ids["owner"]})
	if err := (PostgresAccounts{Pool: pool}).RequestDeletion(ctx, ids["owner"]); err != nil {
		t.Fatal(err)
	}
	saved, err := store.CreateCompany(ownerCtx, CompanyInput{Name: "Another company"})
	if !errors.Is(err, pgx.ErrNoRows) || saved != (Company{}) {
		t.Fatalf("stale account context bypassed deletion check: %+v %v", saved, err)
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.companies").Scan(&count); err != nil || count != 2 {
		t.Fatalf("rejected creation changed existing companies: %d %v", count, err)
	}
	result, err := pool.Exec(ctx, "DELETE FROM pg_temp.accounts WHERE account_id=$1", ids["owner"])
	if err != nil || result.RowsAffected() != 1 {
		t.Fatalf("delete owner account: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.companies").Scan(&count); err != nil || count != 1 {
		t.Fatalf("account deletion did not remove only its own company: %d %v", count, err)
	}
	var owner string
	var remaining Company
	if err := pool.QueryRow(ctx, `
		SELECT account_id::text, company_id::text, name, website_url, contact_email,
			sector, summary, created_at, updated_at
		FROM pg_temp.companies`,
	).Scan(&owner, &remaining.CompanyID, &remaining.Name, &remaining.WebsiteURL, &remaining.ContactEmail,
		&remaining.Sector, &remaining.Summary, &remaining.CreatedAt, &remaining.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	want := created["other"]
	if owner != ids["other"] || remaining.CompanyID != want.CompanyID || remaining.Name != want.Name ||
		!remaining.CreatedAt.Equal(want.CreatedAt) || !remaining.UpdatedAt.Equal(want.UpdatedAt) {
		t.Fatalf("other account's company metadata or ownership changed: %s %+v", owner, remaining)
	}
	for _, field := range []struct {
		name string
		got  *string
		want *string
	}{
		{name: "website", got: remaining.WebsiteURL, want: want.WebsiteURL},
		{name: "email", got: remaining.ContactEmail, want: want.ContactEmail},
		{name: "sector", got: remaining.Sector, want: want.Sector},
		{name: "summary", got: remaining.Summary, want: want.Summary},
	} {
		if field.got == nil || field.want == nil || *field.got != *field.want {
			t.Fatalf("other account's company %s changed", field.name)
		}
	}
}

func TestCompaniesRequiresAccount(t *testing.T) {
	store := PostgresStore{}
	for _, ctx := range []context.Context{
		context.Background(),
		withAccount(context.Background(), Account{ID: "not-a-uuid"}),
	} {
		companies, err := store.Companies(ctx, 25, 0)
		if err == nil || err.Error() != "authenticated account is required" || len(companies) != 0 {
			t.Fatalf("account validation: %+v %v", companies, err)
		}
	}
}

func TestCompaniesRejectsInvalidPagination(t *testing.T) {
	store := PostgresStore{}
	ctx := withAccount(context.Background(), Account{ID: testID})
	for _, test := range []struct {
		limit  int
		offset int
	}{
		{0, 0},
		{-1, 0},
		{102, 0},
		{1, -1},
		{1, 1_000_001},
	} {
		companies, err := store.Companies(ctx, test.limit, test.offset)
		if err == nil || err.Error() != "limit must be between 1 and 101 and offset between 0 and 1000000" || len(companies) != 0 {
			t.Fatalf("invalid limit=%d offset=%d: %+v %v", test.limit, test.offset, companies, err)
		}
	}
}

func TestPostgresCompanies(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	ids := make(map[string]string)
	for _, name := range []string{"owner", "other", "reserved", "deleting", "empty"} {
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO accounts (username, legacy_reserved, deletion_requested_at)
			VALUES ($1, $2, CASE WHEN $3::boolean THEN now() ELSE NULL END)
			RETURNING account_id::text`, name, name == "reserved", name == "deleting").Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}
	created := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	want := make(map[string]Company)
	for _, seed := range []struct {
		name      string
		account   string
		id        string
		createdAt time.Time
	}{
		{"second", "owner", "10000000-0000-4000-8000-000000000001", created},
		{"old", "owner", "f0000000-0000-4000-8000-000000000001", created.Add(-time.Hour)},
		{"first", "owner", "20000000-0000-4000-8000-000000000001", created},
		{"other", "other", "40000000-0000-4000-8000-000000000001", created.Add(time.Hour)},
		{"reserved", "reserved", "50000000-0000-4000-8000-000000000001", created},
		{"deleting", "deleting", "60000000-0000-4000-8000-000000000001", created},
	} {
		company := Company{
			CompanyID: seed.id, Name: seed.name,
			CreatedAt: seed.createdAt, UpdatedAt: seed.createdAt.Add(time.Minute),
		}
		if seed.name != "second" {
			website := "https://example.com/" + seed.name
			email := seed.name + "@example.com"
			sector := "Software tools: " + seed.name
			summary := "Fictional résumé tools.\nCompany: " + seed.name
			company.WebsiteURL = &website
			company.ContactEmail = &email
			company.Sector = &sector
			company.Summary = &summary
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO companies (company_id, account_id, name, website_url, contact_email,
				sector, summary, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, company.CompanyID, ids[seed.account],
			company.Name, company.WebsiteURL, company.ContactEmail, company.Sector, company.Summary,
			company.CreatedAt, company.UpdatedAt); err != nil {
			t.Fatal(err)
		}
		want[seed.name] = company
	}
	store := PostgresStore{Pool: pool}
	ids["missing"] = testID
	for _, test := range []struct {
		name    string
		account string
		limit   int
		offset  int
		want    []string
	}{
		{"all companies", "owner", 25, 0, []string{"first", "second", "old"}},
		{"first page", "owner", 2, 0, []string{"first", "second"}},
		{"second page", "owner", 2, 2, []string{"old"}},
		{"single row", "owner", 1, 1, []string{"second"}},
		{"past last page", "owner", 2, 3, nil},
		{"maximum offset", "owner", 1, 1_000_000, nil},
		{"other account", "other", 25, 0, []string{"other"}},
		{"reserved account", "reserved", 25, 0, nil},
		{"deleting account", "deleting", 25, 0, nil},
		{"missing account", "missing", 25, 0, nil},
		{"empty account", "empty", 25, 0, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			companies, err := store.Companies(withAccount(ctx, Account{ID: ids[test.account]}), test.limit, test.offset)
			if err != nil || len(companies) != len(test.want) {
				t.Fatalf("listed %d companies, want %d: %v", len(companies), len(test.want), err)
			}
			for i, name := range test.want {
				got, expected := companies[i], want[name]
				if got.CompanyID != expected.CompanyID || got.Name != expected.Name ||
					!got.CreatedAt.Equal(expected.CreatedAt) || !got.UpdatedAt.Equal(expected.UpdatedAt) {
					t.Fatalf("company %d: %+v, want %+v", i, got, expected)
				}
				for _, field := range []struct {
					name string
					got  *string
					want *string
				}{
					{name: "website", got: got.WebsiteURL, want: expected.WebsiteURL},
					{name: "email", got: got.ContactEmail, want: expected.ContactEmail},
					{name: "sector", got: got.Sector, want: expected.Sector},
					{name: "summary", got: got.Summary, want: expected.Summary},
				} {
					if field.want == nil {
						if field.got != nil {
							t.Fatalf("company %d %s should be NULL, got %q", i, field.name, *field.got)
						}
					} else if field.got == nil || *field.got != *field.want {
						t.Fatalf("company %d %s differs from expected %q", i, field.name, *field.want)
					}
				}
			}
		})
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO companies (account_id, name, created_at)
		SELECT $1, 'Extra ' || n::text, $2::timestamptz - n * interval '1 second'
		FROM generate_series(1, 99) AS n`, ids["owner"], created.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	ownerCtx := withAccount(ctx, Account{ID: ids["owner"]})
	companies, err := store.Companies(ownerCtx, 101, 0)
	if err != nil || len(companies) != 101 || companies[0].CompanyID != want["first"].CompanyID {
		t.Fatalf("maximum limit did not return the extra pagination row: %d %v", len(companies), err)
	}
	companies, err = store.Companies(ownerCtx, 101, 101)
	if err != nil || len(companies) != 1 || companies[0].Name != "Extra 99" {
		t.Fatalf("last page: %+v %v", companies, err)
	}
	otherCtx := withAccount(ctx, Account{ID: ids["other"]})
	otherBefore, err := store.Companies(otherCtx, 25, 0)
	if err != nil || len(otherBefore) != 1 || otherBefore[0].CompanyID != want["other"].CompanyID {
		t.Fatalf("other account before deletion: %+v %v", otherBefore, err)
	}
	if err := (PostgresAccounts{Pool: pool}).RequestDeletion(ctx, ids["owner"]); err != nil {
		t.Fatal(err)
	}
	if companies, err := store.Companies(ownerCtx, 101, 0); err != nil || len(companies) != 0 {
		t.Fatalf("stale account context exposed deleting account's companies: %d %v", len(companies), err)
	}
	companies, err = store.Companies(otherCtx, 25, 0)
	if err != nil || len(companies) != 1 {
		t.Fatalf("other account's companies changed: %+v %v", companies, err)
	}
	got, expected := companies[0], otherBefore[0]
	if got.CompanyID != expected.CompanyID || got.Name != expected.Name ||
		!got.CreatedAt.Equal(expected.CreatedAt) || !got.UpdatedAt.Equal(expected.UpdatedAt) {
		t.Fatalf("other account's company metadata changed: %+v", got)
	}
	for _, field := range []struct {
		name string
		got  *string
		want *string
	}{
		{name: "website", got: got.WebsiteURL, want: expected.WebsiteURL},
		{name: "email", got: got.ContactEmail, want: expected.ContactEmail},
		{name: "sector", got: got.Sector, want: expected.Sector},
		{name: "summary", got: got.Summary, want: expected.Summary},
	} {
		if field.got == nil || field.want == nil || *field.got != *field.want {
			t.Fatalf("other account's company %s changed", field.name)
		}
	}
}

func TestCompanyRequiresAccount(t *testing.T) {
	store := PostgresStore{}
	for _, ctx := range []context.Context{
		context.Background(),
		withAccount(context.Background(), Account{ID: "not-a-uuid"}),
	} {
		company, err := store.Company(ctx, testID)
		if err == nil || err.Error() != "authenticated account is required" {
			t.Fatalf("account validation error = %v", err)
		}
		if company != (Company{}) {
			t.Fatalf("unauthenticated request returned a company: %+v", company)
		}
	}
}

func TestPostgresCompany(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	ids := make(map[string]string)
	want := make(map[string]Company)
	created := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	for i, name := range []string{"owner", "other", "reserved", "deleting"} {
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO accounts (username, legacy_reserved, deletion_requested_at)
			VALUES ($1, $2, CASE WHEN $3::boolean THEN now() ELSE NULL END)
			RETURNING account_id::text`, name, name == "reserved", name == "deleting").Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[name] = id
		website := "https://example.com/" + name
		email := name + "@example.com"
		sector := "Software tools: " + name
		summary := "Fictional résumé tools.\nCompany: " + name
		company := Company{
			Name: name, WebsiteURL: &website, ContactEmail: &email, Sector: &sector, Summary: &summary,
			CreatedAt: created.Add(time.Duration(i) * time.Hour),
		}
		company.UpdatedAt = company.CreatedAt.Add(time.Minute)
		if err := pool.QueryRow(ctx, `
			INSERT INTO companies (account_id, name, website_url, contact_email, sector, summary, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING company_id::text`, id, company.Name, company.WebsiteURL, company.ContactEmail,
			company.Sector, company.Summary, company.CreatedAt, company.UpdatedAt).Scan(&company.CompanyID); err != nil {
			t.Fatal(err)
		}
		want[name] = company
	}
	nullable := Company{
		Name: "Minimal company", CreatedAt: created.Add(24 * time.Hour),
		UpdatedAt: created.Add(24*time.Hour + time.Minute),
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO companies (account_id, name, created_at, updated_at)
		VALUES ($1, $2, $3, $4) RETURNING company_id::text`, ids["owner"], nullable.Name,
		nullable.CreatedAt, nullable.UpdatedAt).Scan(&nullable.CompanyID); err != nil {
		t.Fatal(err)
	}
	want["nullable"] = nullable
	ids["missing"] = testID
	contexts := make(map[string]context.Context)
	for name, id := range ids {
		contexts[name] = withAccount(ctx, Account{ID: id})
	}
	store := PostgresStore{Pool: pool}
	checkLookup := func(t *testing.T, accountCtx context.Context, companyID string, expected Company, wantErr error) {
		t.Helper()
		got, err := store.Company(accountCtx, companyID)
		if !errors.Is(err, wantErr) {
			t.Fatalf("lookup error = %v, want %v", err, wantErr)
		}
		if err != nil {
			if got != (Company{}) {
				t.Fatalf("failed lookup returned a company: %+v", got)
			}
			return
		}
		if got.CompanyID != expected.CompanyID || got.Name != expected.Name ||
			!got.CreatedAt.Equal(expected.CreatedAt) || !got.UpdatedAt.Equal(expected.UpdatedAt) {
			t.Fatalf("company = %+v, want %+v", got, expected)
		}
		for _, field := range []struct {
			name string
			got  *string
			want *string
		}{
			{name: "website", got: got.WebsiteURL, want: expected.WebsiteURL},
			{name: "email", got: got.ContactEmail, want: expected.ContactEmail},
			{name: "sector", got: got.Sector, want: expected.Sector},
			{name: "summary", got: got.Summary, want: expected.Summary},
		} {
			if field.want == nil {
				if field.got != nil {
					t.Fatalf("company %s should be NULL, got %q", field.name, *field.got)
				}
			} else if field.got == nil || *field.got != *field.want {
				t.Fatalf("company %s differs from expected %q", field.name, *field.want)
			}
		}
	}
	for _, test := range []struct {
		name      string
		account   string
		companyID string
		want      Company
		wantErr   error
	}{
		{"owner company", "owner", want["owner"].CompanyID, want["owner"], nil},
		{"NULL optional fields", "owner", nullable.CompanyID, nullable, nil},
		{"other account's own company", "other", want["other"].CompanyID, want["other"], nil},
		{"owner cannot read other company", "owner", want["other"].CompanyID, Company{}, pgx.ErrNoRows},
		{"other cannot read owner company", "other", want["owner"].CompanyID, Company{}, pgx.ErrNoRows},
		{"missing company", "owner", testID, Company{}, pgx.ErrNoRows},
		{"missing account", "missing", want["owner"].CompanyID, Company{}, pgx.ErrNoRows},
		{"reserved account", "reserved", want["reserved"].CompanyID, Company{}, pgx.ErrNoRows},
		{"deleting account", "deleting", want["deleting"].CompanyID, Company{}, pgx.ErrNoRows},
	} {
		t.Run(test.name, func(t *testing.T) {
			checkLookup(t, contexts[test.account], test.companyID, test.want, test.wantErr)
		})
	}
	if err := (PostgresAccounts{Pool: pool}).RequestDeletion(ctx, ids["owner"]); err != nil {
		t.Fatal(err)
	}
	t.Run("stale owner context after deletion request", func(t *testing.T) {
		checkLookup(t, contexts["owner"], want["owner"].CompanyID, Company{}, pgx.ErrNoRows)
		checkLookup(t, contexts["owner"], nullable.CompanyID, Company{}, pgx.ErrNoRows)
	})
	t.Run("other company unchanged after deletion request", func(t *testing.T) {
		checkLookup(t, contexts["other"], want["other"].CompanyID, want["other"], nil)
	})
}

func TestUpdateCompanyRequiresAccount(t *testing.T) {
	store := PostgresStore{}
	for _, ctx := range []context.Context{
		context.Background(),
		withAccount(context.Background(), Account{ID: "not-a-uuid"}),
	} {
		saved, err := store.UpdateCompany(ctx, testID, CompanyInput{Name: "Updated company"})
		if err == nil || err.Error() != "authenticated account is required" {
			t.Fatalf("account validation error = %v", err)
		}
		if saved != (Company{}) {
			t.Fatalf("unauthenticated request returned a company: %+v", saved)
		}
	}
}

func TestPostgresUpdateCompany(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	var accountID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO accounts (username) VALUES ('owner')
		RETURNING account_id::text`).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	original := Company{
		Name: "Original company", CreatedAt: time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC),
	}
	original.UpdatedAt = original.CreatedAt.Add(time.Minute)
	if err := pool.QueryRow(ctx, `
		INSERT INTO companies (account_id, name, website_url, contact_email,
			sector, summary, created_at, updated_at)
		VALUES ($1, $2, 'https://example.com/original', 'original@example.com',
			'Original sector', 'Original summary', $3, $4)
		RETURNING company_id::text`, accountID, original.Name,
		original.CreatedAt, original.UpdatedAt).Scan(&original.CompanyID); err != nil {
		t.Fatal(err)
	}
	store := PostgresStore{Pool: pool}
	accountCtx := withAccount(ctx, Account{ID: accountID})
	for _, test := range []struct {
		name  string
		input CompanyInput
		want  CompanyInput
	}{
		{
			name: "trim updated fields",
			input: CompanyInput{
				Name:         " \tUpdated Systems\u00a0 ",
				WebsiteURL:   " https://example.com/products \n",
				ContactEmail: "\tcontact@example.com ",
				Sector:       " Software tools\u00a0",
				Summary:      "\n Builds résumé tools.\nSupports small teams. \t",
			},
			want: CompanyInput{
				Name:         "Updated Systems",
				WebsiteURL:   "https://example.com/products",
				ContactEmail: "contact@example.com",
				Sector:       "Software tools",
				Summary:      "Builds résumé tools.\nSupports small teams.",
			},
		},
		{
			name: "clear optional fields",
			input: CompanyInput{
				Name:         " Minimal company ",
				WebsiteURL:   "",
				ContactEmail: " \t ",
				Sector:       "\u00a0\n",
				Summary:      "",
			},
			want: CompanyInput{Name: "Minimal company"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			saved, err := store.UpdateCompany(accountCtx, original.CompanyID, test.input)
			if err != nil {
				t.Fatalf("update company: %v", err)
			}
			if saved.CompanyID != original.CompanyID || !saved.CreatedAt.Equal(original.CreatedAt) ||
				!saved.UpdatedAt.After(original.UpdatedAt) {
				t.Fatalf("unexpected updated company metadata: %+v", saved)
			}

			var owner string
			var stored Company
			if err := pool.QueryRow(ctx, `
				SELECT account_id::text, company_id::text, name, website_url, contact_email,
					sector, summary, created_at, updated_at
				FROM pg_temp.companies WHERE company_id=$1`, original.CompanyID,
			).Scan(&owner, &stored.CompanyID, &stored.Name, &stored.WebsiteURL, &stored.ContactEmail,
				&stored.Sector, &stored.Summary, &stored.CreatedAt, &stored.UpdatedAt); err != nil {
				t.Fatalf("read committed company: %v", err)
			}
			if owner != accountID || stored.CompanyID != saved.CompanyID ||
				!stored.CreatedAt.Equal(saved.CreatedAt) || !stored.UpdatedAt.Equal(saved.UpdatedAt) {
				t.Fatalf("stored company metadata or ownership changed: %s %+v", owner, stored)
			}
			for _, result := range []struct {
				name    string
				company Company
			}{
				{name: "returned", company: saved},
				{name: "stored", company: stored},
			} {
				if result.company.Name != test.want.Name {
					t.Fatalf("%s company name = %q, want %q", result.name, result.company.Name, test.want.Name)
				}
				for _, field := range []struct {
					name string
					got  *string
					want string
				}{
					{name: "website", got: result.company.WebsiteURL, want: test.want.WebsiteURL},
					{name: "email", got: result.company.ContactEmail, want: test.want.ContactEmail},
					{name: "sector", got: result.company.Sector, want: test.want.Sector},
					{name: "summary", got: result.company.Summary, want: test.want.Summary},
				} {
					if field.want == "" {
						if field.got != nil {
							t.Fatalf("%s company %s should be NULL, got %q", result.name, field.name, *field.got)
						}
					} else if field.got == nil || *field.got != field.want {
						t.Fatalf("%s company %s differs from expected %q", result.name, field.name, field.want)
					}
				}
			}
			var count int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.companies").Scan(&count); err != nil || count != 1 {
				t.Fatalf("expected exactly one saved company: %d %v", count, err)
			}
		})
	}
}

func TestPostgresUpdateCompanyRejectsInvalidWrites(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	var accountID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO accounts (username) VALUES ('owner')
		RETURNING account_id::text`).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	website := "https://example.com/original"
	email := "original@example.com"
	sector := "Original sector"
	summary := "Original résumé tools.\nOriginal summary."
	original := Company{
		Name: "Original company", WebsiteURL: &website, ContactEmail: &email,
		Sector: &sector, Summary: &summary,
		CreatedAt: time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC),
	}
	original.UpdatedAt = original.CreatedAt.Add(time.Minute)
	if err := pool.QueryRow(ctx, `
		INSERT INTO companies (account_id, name, website_url, contact_email,
			sector, summary, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING company_id::text`, accountID, original.Name, original.WebsiteURL,
		original.ContactEmail, original.Sector, original.Summary,
		original.CreatedAt, original.UpdatedAt).Scan(&original.CompanyID); err != nil {
		t.Fatal(err)
	}
	store := PostgresStore{Pool: pool}
	accountCtx := withAccount(ctx, Account{ID: accountID})
	for _, test := range []struct {
		name  string
		input string
		valid bool
	}{
		{name: "empty", input: ""},
		{name: "whitespace", input: " \t\n\u00a0 "},
		{name: "too long", input: strings.Repeat("é", 201)},
		{name: "valid limit after rejected updates", input: strings.Repeat("é", 200), valid: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := CompanyInput{
				Name: test.input, WebsiteURL: "https://example.com/updated",
				ContactEmail: "updated@example.com", Sector: "Updated sector",
				Summary: "Updated résumé tools.\nUpdated summary.",
			}
			saved, err := store.UpdateCompany(accountCtx, original.CompanyID, input)
			want := original
			if test.valid {
				if err != nil {
					t.Fatalf("valid update failed after rollback: %v", err)
				}
				if !saved.UpdatedAt.After(original.UpdatedAt) {
					t.Fatalf("valid update did not advance updated_at: %v", saved.UpdatedAt)
				}
				want.Name = input.Name
				want.WebsiteURL = &input.WebsiteURL
				want.ContactEmail = &input.ContactEmail
				want.Sector = &input.Sector
				want.Summary = &input.Summary
				want.UpdatedAt = saved.UpdatedAt
			} else {
				var constraint *pgconn.PgError
				if !errors.As(err, &constraint) || constraint.Code != "23514" || saved != (Company{}) {
					t.Fatalf("invalid name did not return a constraint error and empty company: %+v %v", saved, err)
				}
			}

			var owner string
			var stored Company
			if err := pool.QueryRow(ctx, `
				SELECT account_id::text, company_id::text, name, website_url, contact_email,
					sector, summary, created_at, updated_at
				FROM pg_temp.companies WHERE company_id=$1`, original.CompanyID,
			).Scan(&owner, &stored.CompanyID, &stored.Name, &stored.WebsiteURL, &stored.ContactEmail,
				&stored.Sector, &stored.Summary, &stored.CreatedAt, &stored.UpdatedAt); err != nil {
				t.Fatalf("read company after update: %v", err)
			}
			if owner != accountID {
				t.Fatalf("company owner = %s, want %s", owner, accountID)
			}
			for _, result := range []struct {
				name    string
				company Company
			}{
				{name: "stored", company: stored},
				{name: "returned", company: saved},
			} {
				if result.name == "returned" && !test.valid {
					continue
				}
				got := result.company
				if got.CompanyID != want.CompanyID || got.Name != want.Name ||
					!got.CreatedAt.Equal(want.CreatedAt) || !got.UpdatedAt.Equal(want.UpdatedAt) {
					t.Fatalf("%s company metadata = %+v, want %+v", result.name, got, want)
				}
				for _, field := range []struct {
					name string
					got  *string
					want *string
				}{
					{name: "website", got: got.WebsiteURL, want: want.WebsiteURL},
					{name: "email", got: got.ContactEmail, want: want.ContactEmail},
					{name: "sector", got: got.Sector, want: want.Sector},
					{name: "summary", got: got.Summary, want: want.Summary},
				} {
					if field.got == nil || field.want == nil || *field.got != *field.want {
						t.Fatalf("%s company %s differs from expected value", result.name, field.name)
					}
				}
			}
			var count int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.companies").Scan(&count); err != nil || count != 1 {
				t.Fatalf("expected exactly one saved company: %d %v", count, err)
			}
		})
	}
}

func TestPostgresUpdateCompanyAccountIsolation(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	ids := make(map[string]string)
	companies := make(map[string]Company)
	created := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	for i, name := range []string{"owner", "other", "reserved", "deleting"} {
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO accounts (username, legacy_reserved, deletion_requested_at)
			VALUES ($1, $2, CASE WHEN $3::boolean THEN now() ELSE NULL END)
			RETURNING account_id::text`, name, name == "reserved", name == "deleting").Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[name] = id
		website := "https://example.com/" + name
		email := name + "@example.com"
		sector := "Software tools: " + name
		summary := "Fictional résumé tools.\nCompany: " + name
		company := Company{
			Name: name + " company", WebsiteURL: &website, ContactEmail: &email,
			Sector: &sector, Summary: &summary,
			CreatedAt: created.Add(time.Duration(i) * time.Hour),
		}
		company.UpdatedAt = company.CreatedAt.Add(time.Minute)
		if err := pool.QueryRow(ctx, `
			INSERT INTO companies (account_id, name, website_url, contact_email,
				sector, summary, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING company_id::text`, id, company.Name, company.WebsiteURL, company.ContactEmail,
			company.Sector, company.Summary, company.CreatedAt, company.UpdatedAt).Scan(&company.CompanyID); err != nil {
			t.Fatal(err)
		}
		companies[name] = company
	}
	ids["missing"] = testID
	contexts := make(map[string]context.Context)
	for name, id := range ids {
		contexts[name] = withAccount(ctx, Account{ID: id})
	}
	store := PostgresStore{Pool: pool}
	input := CompanyInput{
		Name: "Changed company", WebsiteURL: "https://example.com/changed",
		ContactEmail: "changed@example.com", Sector: "Changed sector",
		Summary: "Changed résumé tools.\nChanged summary.",
	}
	for _, test := range []struct {
		name            string
		account         string
		companyID       string
		requestDeletion bool
	}{
		{name: "owner cannot update other company", account: "owner", companyID: companies["other"].CompanyID},
		{name: "other cannot update owner company", account: "other", companyID: companies["owner"].CompanyID},
		{name: "missing company", account: "owner", companyID: testID},
		{name: "missing account", account: "missing", companyID: companies["owner"].CompanyID},
		{name: "reserved account", account: "reserved", companyID: companies["reserved"].CompanyID},
		{name: "deleting account", account: "deleting", companyID: companies["deleting"].CompanyID},
		{
			name: "stale owner context after deletion request", account: "owner",
			companyID: companies["owner"].CompanyID, requestDeletion: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.requestDeletion {
				if err := (PostgresAccounts{Pool: pool}).RequestDeletion(ctx, ids[test.account]); err != nil {
					t.Fatal(err)
				}
			}
			saved, err := store.UpdateCompany(contexts[test.account], test.companyID, input)
			if !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("update error = %v, want pgx.ErrNoRows", err)
			}
			if saved != (Company{}) {
				t.Fatalf("rejected update returned a company: %+v", saved)
			}
			var count int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.companies").Scan(&count); err != nil || count != len(companies) {
				t.Fatalf("company count = %d, want %d: %v", count, len(companies), err)
			}
			for name, want := range companies {
				var owner string
				var stored Company
				if err := pool.QueryRow(ctx, `
					SELECT account_id::text, company_id::text, name, website_url, contact_email,
						sector, summary, created_at, updated_at
					FROM pg_temp.companies WHERE company_id=$1`, want.CompanyID,
				).Scan(&owner, &stored.CompanyID, &stored.Name, &stored.WebsiteURL, &stored.ContactEmail,
					&stored.Sector, &stored.Summary, &stored.CreatedAt, &stored.UpdatedAt); err != nil {
					t.Fatalf("read %s company after rejected update: %v", name, err)
				}
				if owner != ids[name] || stored.CompanyID != want.CompanyID || stored.Name != want.Name ||
					!stored.CreatedAt.Equal(want.CreatedAt) || !stored.UpdatedAt.Equal(want.UpdatedAt) {
					t.Fatalf("%s company metadata or ownership changed: %s %+v", name, owner, stored)
				}
				for _, field := range []struct {
					name string
					got  *string
					want *string
				}{
					{name: "website", got: stored.WebsiteURL, want: want.WebsiteURL},
					{name: "email", got: stored.ContactEmail, want: want.ContactEmail},
					{name: "sector", got: stored.Sector, want: want.Sector},
					{name: "summary", got: stored.Summary, want: want.Summary},
				} {
					if field.got == nil || field.want == nil || *field.got != *field.want {
						t.Fatalf("%s company %s changed after rejected update", name, field.name)
					}
				}
			}
		})
	}
}

func TestDeleteCompanyRequiresAccount(t *testing.T) {
	store := PostgresStore{}
	for _, ctx := range []context.Context{
		context.Background(),
		withAccount(context.Background(), Account{ID: "not-a-uuid"}),
	} {
		err := store.DeleteCompany(ctx, testID)
		if err == nil || err.Error() != "authenticated account is required" {
			t.Fatalf("account validation error = %v", err)
		}
	}
}

func TestPostgresDeleteCompany(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	ids := make(map[string]string)
	for _, name := range []string{"owner", "other"} {
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO accounts (username) VALUES ($1)
			RETURNING account_id::text`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}
	seeds := []struct{ name, account string }{
		{"target", "owner"},
		{"kept", "owner"},
		{"other", "other"},
	}
	companies := make(map[string]Company)
	created := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	for i, seed := range seeds {
		website := "https://example.com/" + seed.name
		email := seed.name + "@example.com"
		sector := "Software tools: " + seed.name
		summary := "Fictional résumé tools.\nCompany: " + seed.name
		company := Company{
			Name: seed.name + " company", WebsiteURL: &website, ContactEmail: &email,
			Sector: &sector, Summary: &summary,
			CreatedAt: created.Add(time.Duration(i) * time.Hour),
		}
		company.UpdatedAt = company.CreatedAt.Add(time.Minute)
		if err := pool.QueryRow(ctx, `
			INSERT INTO companies (account_id, name, website_url, contact_email,
				sector, summary, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING company_id::text`, ids[seed.account], company.Name, company.WebsiteURL,
			company.ContactEmail, company.Sector, company.Summary,
			company.CreatedAt, company.UpdatedAt).Scan(&company.CompanyID); err != nil {
			t.Fatal(err)
		}
		companies[seed.name] = company
	}
	store := PostgresStore{Pool: pool}
	ownerCtx := withAccount(ctx, Account{ID: ids["owner"]})
	for _, test := range []struct {
		name    string
		wantErr error
	}{
		{name: "delete own company"},
		{name: "already deleted", wantErr: pgx.ErrNoRows},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := store.DeleteCompany(ownerCtx, companies["target"].CompanyID); !errors.Is(err, test.wantErr) {
				t.Fatalf("delete error = %v, want %v", err, test.wantErr)
			}
			var targetID string
			if err := pool.QueryRow(ctx, `
				SELECT company_id::text FROM pg_temp.companies WHERE company_id=$1`,
				companies["target"].CompanyID).Scan(&targetID); !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("deleted company lookup error = %v, want pgx.ErrNoRows", err)
			}
			var count int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.companies").Scan(&count); err != nil || count != 2 {
				t.Fatalf("remaining companies = %d, want 2: %v", count, err)
			}
			for _, seed := range seeds {
				if seed.name == "target" {
					continue
				}
				want := companies[seed.name]
				var owner string
				var stored Company
				if err := pool.QueryRow(ctx, `
					SELECT account_id::text, company_id::text, name, website_url, contact_email,
						sector, summary, created_at, updated_at
					FROM pg_temp.companies WHERE company_id=$1`, want.CompanyID,
				).Scan(&owner, &stored.CompanyID, &stored.Name, &stored.WebsiteURL, &stored.ContactEmail,
					&stored.Sector, &stored.Summary, &stored.CreatedAt, &stored.UpdatedAt); err != nil {
					t.Fatalf("read remaining %s company: %v", seed.name, err)
				}
				if owner != ids[seed.account] || stored.CompanyID != want.CompanyID || stored.Name != want.Name ||
					!stored.CreatedAt.Equal(want.CreatedAt) || !stored.UpdatedAt.Equal(want.UpdatedAt) {
					t.Fatalf("%s company metadata or ownership changed: %s %+v", seed.name, owner, stored)
				}
				for _, field := range []struct {
					name string
					got  *string
					want *string
				}{
					{name: "website", got: stored.WebsiteURL, want: want.WebsiteURL},
					{name: "email", got: stored.ContactEmail, want: want.ContactEmail},
					{name: "sector", got: stored.Sector, want: want.Sector},
					{name: "summary", got: stored.Summary, want: want.Summary},
				} {
					if field.got == nil || field.want == nil || *field.got != *field.want {
						t.Fatalf("remaining %s company %s changed", seed.name, field.name)
					}
				}
			}
		})
	}
}

func TestPostgresDeleteCompanyAccountIsolation(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	ids := make(map[string]string)
	companies := make(map[string]Company)
	created := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	for i, name := range []string{"owner", "other", "reserved", "deleting"} {
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO accounts (username, legacy_reserved, deletion_requested_at)
			VALUES ($1, $2, CASE WHEN $3::boolean THEN now() ELSE NULL END)
			RETURNING account_id::text`, name, name == "reserved", name == "deleting").Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[name] = id
		website := "https://example.com/" + name
		email := name + "@example.com"
		sector := "Software tools: " + name
		summary := "Fictional résumé tools.\nCompany: " + name
		company := Company{
			Name: name + " company", WebsiteURL: &website, ContactEmail: &email,
			Sector: &sector, Summary: &summary,
			CreatedAt: created.Add(time.Duration(i) * time.Hour),
		}
		company.UpdatedAt = company.CreatedAt.Add(time.Minute)
		if err := pool.QueryRow(ctx, `
			INSERT INTO companies (account_id, name, website_url, contact_email,
				sector, summary, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING company_id::text`, id, company.Name, company.WebsiteURL, company.ContactEmail,
			company.Sector, company.Summary, company.CreatedAt, company.UpdatedAt).Scan(&company.CompanyID); err != nil {
			t.Fatal(err)
		}
		companies[name] = company
	}
	ids["missing"] = testID
	contexts := make(map[string]context.Context)
	for name, id := range ids {
		contexts[name] = withAccount(ctx, Account{ID: id})
	}
	store := PostgresStore{Pool: pool}
	for _, test := range []struct {
		name            string
		account         string
		companyID       string
		requestDeletion bool
	}{
		{name: "owner cannot delete other company", account: "owner", companyID: companies["other"].CompanyID},
		{name: "other cannot delete owner company", account: "other", companyID: companies["owner"].CompanyID},
		{name: "missing company", account: "owner", companyID: testID},
		{name: "missing account", account: "missing", companyID: companies["owner"].CompanyID},
		{name: "reserved account", account: "reserved", companyID: companies["reserved"].CompanyID},
		{name: "deleting account", account: "deleting", companyID: companies["deleting"].CompanyID},
		{
			name: "stale owner context after deletion request", account: "owner",
			companyID: companies["owner"].CompanyID, requestDeletion: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.requestDeletion {
				if err := (PostgresAccounts{Pool: pool}).RequestDeletion(ctx, ids[test.account]); err != nil {
					t.Fatal(err)
				}
			}
			err := store.DeleteCompany(contexts[test.account], test.companyID)
			if !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("delete error = %v, want pgx.ErrNoRows", err)
			}
			var count int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM pg_temp.companies").Scan(&count); err != nil || count != len(companies) {
				t.Fatalf("company count = %d, want %d: %v", count, len(companies), err)
			}
			for name, want := range companies {
				var owner string
				var stored Company
				if err := pool.QueryRow(ctx, `
					SELECT account_id::text, company_id::text, name, website_url, contact_email,
						sector, summary, created_at, updated_at
					FROM pg_temp.companies WHERE company_id=$1`, want.CompanyID,
				).Scan(&owner, &stored.CompanyID, &stored.Name, &stored.WebsiteURL, &stored.ContactEmail,
					&stored.Sector, &stored.Summary, &stored.CreatedAt, &stored.UpdatedAt); err != nil {
					t.Fatalf("read %s company after rejected deletion: %v", name, err)
				}
				if owner != ids[name] || stored.CompanyID != want.CompanyID || stored.Name != want.Name ||
					!stored.CreatedAt.Equal(want.CreatedAt) || !stored.UpdatedAt.Equal(want.UpdatedAt) {
					t.Fatalf("%s company metadata or ownership changed: %s %+v", name, owner, stored)
				}
				for _, field := range []struct {
					name string
					got  *string
					want *string
				}{
					{name: "website", got: stored.WebsiteURL, want: want.WebsiteURL},
					{name: "email", got: stored.ContactEmail, want: want.ContactEmail},
					{name: "sector", got: stored.Sector, want: want.Sector},
					{name: "summary", got: stored.Summary, want: want.Summary},
				} {
					if field.got == nil || field.want == nil || *field.got != *field.want {
						t.Fatalf("%s company %s changed after rejected deletion", name, field.name)
					}
				}
			}
		})
	}
}
