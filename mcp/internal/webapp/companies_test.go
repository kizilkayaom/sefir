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
