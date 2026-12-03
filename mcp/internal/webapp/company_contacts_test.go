package webapp

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestCompanyContactsRequiresAccount(t *testing.T) {
	store := PostgresStore{}
	for _, ctx := range []context.Context{
		context.Background(),
		withAccount(context.Background(), Account{ID: "not-a-uuid"}),
	} {
		contacts, err := store.CompanyContacts(ctx, testID, 25, 0)
		if err == nil || err.Error() != "authenticated account is required" || len(contacts) != 0 {
			t.Fatalf("account validation: %+v %v", contacts, err)
		}
	}
}

func TestCompanyContactsRejectsInvalidCompanyID(t *testing.T) {
	store := PostgresStore{}
	ctx := withAccount(context.Background(), Account{ID: testID})
	for _, id := range []string{"", "not-a-uuid", " " + testID, testID + " ", testID + "extra", testID + "\x00"} {
		contacts, err := store.CompanyContacts(ctx, id, 25, 0)
		if err == nil || err.Error() != "company ID must be a valid UUID" || len(contacts) != 0 {
			t.Fatalf("company validation for %q: %+v %v", id, contacts, err)
		}
	}
}

func TestCompanyContactsRejectsInvalidPagination(t *testing.T) {
	store := PostgresStore{}
	ctx := withAccount(context.Background(), Account{ID: testID})
	for _, test := range []struct {
		limit  int
		offset int
	}{
		{0, 0}, {-1, 0}, {102, 0}, {1, -1}, {1, 1_000_001},
	} {
		contacts, err := store.CompanyContacts(ctx, testID, test.limit, test.offset)
		if err == nil || err.Error() != "limit must be between 1 and 101 and offset between 0 and 1000000" || len(contacts) != 0 {
			t.Fatalf("invalid limit=%d offset=%d: %+v %v", test.limit, test.offset, contacts, err)
		}
	}
}

func TestPostgresCompanyContacts(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
		`ALTER TABLE pg_temp.contacts ADD CONSTRAINT contacts_account_company_fkey
			FOREIGN KEY (account_id, company_id) REFERENCES pg_temp.companies (account_id, company_id)
			ON DELETE SET NULL (company_id)`,
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	accounts := make(map[string]string)
	for _, name := range []string{"owner", "other", "reserved", "deleting"} {
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO accounts (username, legacy_reserved, deletion_requested_at)
			VALUES ($1, $2, CASE WHEN $3::boolean THEN now() ELSE NULL END)
			RETURNING account_id::text`, name, name == "reserved", name == "deleting").Scan(&id); err != nil {
			t.Fatal(err)
		}
		accounts[name] = id
	}
	companies := make(map[string]string)
	for _, seed := range []struct{ name, account string }{
		{"primary", "owner"}, {"second", "owner"}, {"empty", "owner"},
		{"other", "other"}, {"reserved", "reserved"}, {"deleting", "deleting"},
	} {
		var id string
		if err := pool.QueryRow(ctx, `
			INSERT INTO companies (account_id, name) VALUES ($1, $2)
			RETURNING company_id::text`, accounts[seed.account], seed.name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		companies[seed.name] = id
	}
	created := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	want := make(map[string]Contact)
	for _, seed := range []struct {
		name, account, company, id, status string
		createdAt                          time.Time
	}{
		{"second", "owner", "primary", "10000000-0000-4000-8000-000000000001", "proposed", created},
		{"first", "owner", "primary", "20000000-0000-4000-8000-000000000001", "confirmed", created},
		{"old", "owner", "primary", "f0000000-0000-4000-8000-000000000001", "confirmed", created.Add(-time.Hour)},
		{"different company", "owner", "second", "30000000-0000-4000-8000-000000000001", "confirmed", created.Add(time.Hour)},
		{"unlinked", "owner", "", "40000000-0000-4000-8000-000000000001", "confirmed", created.Add(time.Hour)},
		{"other", "other", "other", "50000000-0000-4000-8000-000000000001", "confirmed", created},
		{"reserved", "reserved", "reserved", "60000000-0000-4000-8000-000000000001", "confirmed", created},
		{"deleting", "deleting", "deleting", "70000000-0000-4000-8000-000000000001", "confirmed", created},
	} {
		contact := Contact{ID: seed.id, Status: seed.status, CreatedAt: seed.createdAt}
		if seed.company != "" {
			companyID := companies[seed.company]
			contact.CompanyID = &companyID
		}
		if seed.name != "second" {
			name, email, organization := seed.name, "contact@example.com", "Organization notes"
			role, contextText := "Engineer", "Fictional résumé context.\nSecond line."
			contact.Name, contact.Email, contact.Organization = &name, &email, &organization
			contact.Role, contact.Context = &role, &contextText
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO contacts (id, account_id, name, email, organization, company_id, role, context, status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, contact.ID, accounts[seed.account],
			contact.Name, contact.Email, contact.Organization, contact.CompanyID, contact.Role,
			contact.Context, contact.Status, contact.CreatedAt); err != nil {
			t.Fatal(err)
		}
		want[seed.name] = contact
	}
	store := PostgresStore{Pool: pool}
	accounts["missing"], companies["missing"] = testID, testID
	for _, test := range []struct {
		name, account, company string
		limit, offset          int
		want                   []string
		wantErr                error
	}{
		{name: "all linked contacts", account: "owner", company: "primary", limit: 25, want: []string{"first", "second", "old"}},
		{name: "first page", account: "owner", company: "primary", limit: 2, want: []string{"first", "second"}},
		{name: "next page", account: "owner", company: "primary", limit: 2, offset: 2, want: []string{"old"}},
		{name: "single row", account: "owner", company: "primary", limit: 1, offset: 1, want: []string{"second"}},
		{name: "past last page", account: "owner", company: "primary", limit: 25, offset: 3},
		{name: "maximum offset", account: "owner", company: "primary", limit: 1, offset: 1_000_000},
		{name: "empty company", account: "owner", company: "empty", limit: 25},
		{name: "second company", account: "owner", company: "second", limit: 25, want: []string{"different company"}},
		{name: "other account", account: "other", company: "other", limit: 25, want: []string{"other"}},
		{name: "foreign company", account: "owner", company: "other", limit: 25, wantErr: pgx.ErrNoRows},
		{name: "foreign empty company", account: "other", company: "empty", limit: 25, wantErr: pgx.ErrNoRows},
		{name: "missing company", account: "owner", company: "missing", limit: 25, wantErr: pgx.ErrNoRows},
		{name: "missing account", account: "missing", company: "primary", limit: 25, wantErr: pgx.ErrNoRows},
		{name: "reserved account", account: "reserved", company: "reserved", limit: 25, wantErr: pgx.ErrNoRows},
		{name: "deleting account", account: "deleting", company: "deleting", limit: 25, wantErr: pgx.ErrNoRows},
	} {
		t.Run(test.name, func(t *testing.T) {
			contacts, err := store.CompanyContacts(withAccount(ctx, Account{ID: accounts[test.account]}), companies[test.company], test.limit, test.offset)
			if !errors.Is(err, test.wantErr) || len(contacts) != len(test.want) {
				t.Fatalf("listed %d contacts, want %d: %v", len(contacts), len(test.want), err)
			}
			for i, name := range test.want {
				got, expected := contacts[i], want[name]
				if !got.CreatedAt.Equal(expected.CreatedAt) {
					t.Fatalf("contact %d timestamp changed: %+v", i, got)
				}
				got.CreatedAt = expected.CreatedAt
				if !reflect.DeepEqual(got, expected) {
					t.Fatalf("contact %d fields or order changed: %+v, want %+v", i, got, expected)
				}
			}
		})
	}
	ownerCtx := withAccount(ctx, Account{ID: accounts["owner"]})
	t.Run("maximum limit includes the extra pagination row", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `
			INSERT INTO contacts (account_id, company_id, name, created_at)
			SELECT $1::uuid, $2::uuid, 'Extra ' || n, $3::timestamptz
			FROM generate_series(1, 99) AS n`, accounts["owner"], companies["primary"], created.Add(-2*time.Hour)); err != nil {
			t.Fatal(err)
		}
		first, err := store.CompanyContacts(ownerCtx, companies["primary"], 101, 0)
		if err != nil || len(first) != 101 || first[0].ID != want["first"].ID {
			t.Fatalf("first page: %d contacts, %v", len(first), err)
		}
		last, err := store.CompanyContacts(ownerCtx, companies["primary"], 101, 101)
		if err != nil || len(last) != 1 {
			t.Fatalf("last page: %d contacts, %v", len(last), err)
		}
		for _, contact := range first {
			if contact.ID == last[0].ID {
				t.Fatal("contact appeared on both pages")
			}
		}
	})
	t.Run("deleted company is unavailable", func(t *testing.T) {
		if err := store.DeleteCompany(ownerCtx, companies["primary"]); err != nil {
			t.Fatal(err)
		}
		contacts, err := store.CompanyContacts(ownerCtx, companies["primary"], 25, 0)
		if !errors.Is(err, pgx.ErrNoRows) || len(contacts) != 0 {
			t.Fatalf("deleted company lookup: %+v %v", contacts, err)
		}
	})
	t.Run("stale account context cannot expose contacts", func(t *testing.T) {
		if err := (PostgresAccounts{Pool: pool}).RequestDeletion(ctx, accounts["owner"]); err != nil {
			t.Fatal(err)
		}
		contacts, err := store.CompanyContacts(ownerCtx, companies["second"], 25, 0)
		if !errors.Is(err, pgx.ErrNoRows) || len(contacts) != 0 {
			t.Fatalf("deleting account lookup: %+v %v", contacts, err)
		}
	})
	t.Run("cancelled context is propagated", func(t *testing.T) {
		cancelled, stop := context.WithCancel(withAccount(ctx, Account{ID: accounts["other"]}))
		stop()
		contacts, err := store.CompanyContacts(cancelled, companies["other"], 25, 0)
		if !errors.Is(err, context.Canceled) || len(contacts) != 0 {
			t.Fatalf("cancelled lookup: %+v %v", contacts, err)
		}
	})
}
