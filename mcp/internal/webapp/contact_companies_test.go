package webapp

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestPostgresSaveContactCompanySelection(t *testing.T) {
	pool := accountTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, query := range []string{
		"CREATE TEMP TABLE companies (LIKE public.companies INCLUDING ALL)",
		"ALTER TABLE pg_temp.companies ADD FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id) ON DELETE CASCADE",
		"ALTER TABLE pg_temp.contacts ADD CONSTRAINT contacts_account_id_fkey FOREIGN KEY (account_id) REFERENCES pg_temp.accounts(account_id)",
		`ALTER TABLE pg_temp.contacts ADD CONSTRAINT contacts_account_company_fkey
			FOREIGN KEY (account_id, company_id) REFERENCES pg_temp.companies (account_id, company_id)
			ON DELETE SET NULL (company_id)`,
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	accounts := make(map[string]string)
	for _, name := range []string{"owner", "other"} {
		var id string
		if err := pool.QueryRow(ctx, "INSERT INTO accounts (username) VALUES ($1) RETURNING account_id::text", name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		accounts[name] = id
	}
	store := PostgresStore{Pool: pool}
	ownerCtx := withAccount(ctx, Account{ID: accounts["owner"]})
	otherCtx := withAccount(ctx, Account{ID: accounts["other"]})
	companies := make(map[string]string)
	for _, name := range []string{"original", "replacement", "other"} {
		accountCtx := ownerCtx
		if name == "other" {
			accountCtx = otherCtx
		}
		company, err := store.CreateCompany(accountCtx, CompanyInput{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		companies[name] = company.CompanyID
	}
	checkLink := func(t *testing.T, contact Contact, want string) {
		t.Helper()
		if want == "" {
			if contact.CompanyID != nil {
				t.Fatalf("expected a null company, got %q", *contact.CompanyID)
			}
		} else if contact.CompanyID == nil || *contact.CompanyID != want {
			t.Fatalf("wrong company in saved contact: %+v, want %s", contact, want)
		}
		contacts, err := store.Contacts(ownerCtx, 25, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, listed := range contacts {
			if listed.ID == contact.ID {
				if (listed.CompanyID == nil) != (contact.CompanyID == nil) ||
					(listed.CompanyID != nil && *listed.CompanyID != *contact.CompanyID) {
					t.Fatalf("listed company differs from saved company: %+v", listed)
				}
				return
			}
		}
		t.Fatal("saved contact is missing from the list")
	}
	input := ContactInput{Name: "Contact", Email: "contact@example.com", Organization: "Original organization", Status: "confirmed"}
	empty := ""
	original, replacement, other := companies["original"], companies["replacement"], companies["other"]
	var contact Contact
	for _, test := range []struct {
		name    string
		company *string
		want    string
	}{
		{name: "create without selection"},
		{name: "create with empty selection", company: &empty},
		{name: "create with company", company: &original, want: original},
	} {
		t.Run(test.name, func(t *testing.T) {
			input.CompanyID = test.company
			saved, err := store.SaveContact(ownerCtx, "", input)
			if err != nil {
				t.Fatal(err)
			}
			checkLink(t, saved, test.want)
			contact = saved
		})
	}
	if t.Failed() {
		return
	}
	for _, test := range []struct {
		name    string
		company *string
		want    string
	}{
		{name: "preserve omitted selection", want: original},
		{name: "replace company", company: &replacement, want: replacement},
		{name: "clear company", company: &empty},
		{name: "preserve unlinked contact"},
		{name: "link existing contact", company: &original, want: original},
	} {
		t.Run(test.name, func(t *testing.T) {
			input.CompanyID = test.company
			saved, err := store.SaveContact(ownerCtx, contact.ID, input)
			if err != nil {
				t.Fatal(err)
			}
			checkLink(t, saved, test.want)
			if saved.ID != contact.ID || !saved.CreatedAt.Equal(contact.CreatedAt) ||
				saved.Organization == nil || *saved.Organization != input.Organization {
				t.Fatalf("company selection changed contact identity or organization: %+v", saved)
			}
		})
	}
	otherInput := input
	otherInput.CompanyID = &other
	otherContact, err := store.SaveContact(otherCtx, "", otherInput)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func(t *testing.T) string {
		t.Helper()
		var data string
		if err := pool.QueryRow(ctx, "SELECT jsonb_agg(to_jsonb(c) ORDER BY id)::text FROM pg_temp.contacts c").Scan(&data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	before := snapshot(t)
	missing := "99999999-9999-4999-8999-999999999999"
	for _, test := range []struct {
		name    string
		id      string
		company string
		wantErr error
	}{
		{name: "create with another account company", company: other, wantErr: ErrCompanyUnavailable},
		{name: "update with another account company", id: contact.ID, company: other, wantErr: ErrCompanyUnavailable},
		{name: "create with missing company", company: missing, wantErr: ErrCompanyUnavailable},
		{name: "update with missing company", id: contact.ID, company: missing, wantErr: ErrCompanyUnavailable},
		{name: "cannot update another account contact", id: otherContact.ID, company: original, wantErr: pgx.ErrNoRows},
	} {
		t.Run(test.name, func(t *testing.T) {
			rejected := input
			rejected.Name = "Rejected change"
			rejected.CompanyID = &test.company
			saved, err := store.SaveContact(ownerCtx, test.id, rejected)
			if !errors.Is(err, test.wantErr) || saved != (Contact{}) {
				t.Fatalf("wrong rejection: %+v %v", saved, err)
			}
			if snapshot(t) != before {
				t.Fatal("rejected selection changed stored contacts")
			}
		})
	}
	t.Run("unrelated foreign key error is preserved", func(t *testing.T) {
		missingCtx := withAccount(ctx, Account{ID: missing})
		unlinked := input
		unlinked.CompanyID = nil
		_, err := store.SaveContact(missingCtx, "", unlinked)
		var pgError *pgconn.PgError
		if errors.Is(err, ErrCompanyUnavailable) || !errors.As(err, &pgError) ||
			pgError.Code != "23503" || pgError.ConstraintName != "contacts_account_id_fkey" {
			t.Fatalf("unrelated foreign key error was changed: %v", err)
		}
		if snapshot(t) != before {
			t.Fatal("rejected account changed stored contacts")
		}
	})
	t.Run("deleting company preserves contact", func(t *testing.T) {
		if err := store.DeleteCompany(ownerCtx, original); err != nil {
			t.Fatal(err)
		}
		input.CompanyID = nil
		saved, err := store.SaveContact(ownerCtx, contact.ID, input)
		if err != nil {
			t.Fatal(err)
		}
		checkLink(t, saved, "")
		if saved.Organization == nil || *saved.Organization != input.Organization {
			t.Fatalf("company deletion changed contact organization: %+v", saved)
		}
		input.CompanyID = &original
		if _, err := store.SaveContact(ownerCtx, contact.ID, input); !errors.Is(err, ErrCompanyUnavailable) {
			t.Fatalf("deleted company could be selected again: %v", err)
		}
		contacts, err := store.Contacts(otherCtx, 25, 0)
		if err != nil || len(contacts) != 1 || contacts[0].CompanyID == nil || *contacts[0].CompanyID != other {
			t.Fatalf("company deletion changed the other account link: %+v %v", contacts, err)
		}
	})
}
