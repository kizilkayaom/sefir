package catalogue

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func contactToolSession(t *testing.T, ctx context.Context, pool *pgxpool.Pool) *mcp.ClientSession {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "catalogue-test", Version: "1.0.0"}, nil)
	RegisterTools(server, pool)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { serverSession.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "contact-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func TestConfirmedContactToolCompanySchema(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session := contactToolSession(t, ctx, nil)
	result, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range result.Tools {
		if tool.Name != "get_confirmed_contact" {
			continue
		}
		data, err := json.Marshal(tool.OutputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]json.RawMessage
			Required   []string
		}
		if err := json.Unmarshal(data, &schema); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(schema.Required, "company_id") {
			t.Fatal("company_id must be present even when null")
		}
		var companySchema map[string]any
		if err := json.Unmarshal(schema.Properties["company_id"], &companySchema); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{
			"anyOf": []any{
				map[string]any{"type": "string", "format": "uuid"},
				map[string]any{"type": "null"},
			},
		}
		if !reflect.DeepEqual(companySchema, want) {
			t.Fatalf("company schema = %#v, want %#v", companySchema, want)
		}
		return
	}
	t.Fatal("get_confirmed_contact tool was not registered")
}

func TestPostgresConfirmedContacts(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	if config.ConnConfig.Database != "sefir_test" {
		t.Fatal("test must use sefir_test")
	}
	config.MaxConns = 1
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, "CREATE TEMP TABLE contacts (LIKE public.contacts INCLUDING ALL)"); err != nil {
		t.Fatal(err)
	}
	session := contactToolSession(t, ctx, pool)
	companyID := "22222222-2222-4222-8222-222222222222"
	name, email, organization := "Alex Example", "alex@example.com", "Example company"
	role, contactContext := "Engineer", "Met at a fictional demo."
	for _, test := range []struct {
		name      string
		id        string
		companyID *string
		status    string
	}{
		{name: "linked contact", id: "11111111-1111-4111-8111-111111111111", companyID: &companyID, status: "confirmed"},
		{name: "unlinked contact", id: "33333333-3333-4333-8333-333333333333", status: "confirmed"},
		{name: "unconfirmed contact", id: "44444444-4444-4444-8444-444444444444", companyID: &companyID, status: "proposed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := pool.Exec(ctx, `
				INSERT INTO contacts (id, name, email, organization, company_id, role, context, status)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
				test.id, name, email, organization, test.companyID, role, contactContext, test.status)
			if err != nil {
				t.Fatal(err)
			}
			contact, lookupErr := GetConfirmedContact(ctx, pool, test.id)
			result, err := session.CallTool(ctx, &mcp.CallToolParams{
				Name: "get_confirmed_contact", Arguments: map[string]any{"contact_id": test.id},
			})
			if err != nil {
				t.Fatal(err)
			}
			if test.status != "confirmed" {
				if !errors.Is(lookupErr, pgx.ErrNoRows) || contact != (Contact{}) {
					t.Fatalf("unconfirmed contact lookup = %+v, %v", contact, lookupErr)
				}
				if !result.IsError || result.StructuredContent != nil {
					t.Fatalf("tool returned unconfirmed contact: %+v", result)
				}
				return
			}
			want := Contact{
				ID: test.id, Name: &name, Email: &email, Organization: &organization,
				CompanyID: test.companyID, Role: &role, Context: &contactContext,
			}
			if lookupErr != nil || !reflect.DeepEqual(contact, want) {
				t.Fatalf("contact = %+v, %v; want %+v", contact, lookupErr, want)
			}
			if result.IsError {
				t.Fatalf("tool rejected confirmed contact: %+v", result)
			}
			data, err := json.Marshal(result.StructuredContent)
			if err != nil {
				t.Fatal(err)
			}
			var structured map[string]any
			if err := json.Unmarshal(data, &structured); err != nil {
				t.Fatal(err)
			}
			var expectedCompany any
			if test.companyID != nil {
				expectedCompany = *test.companyID
			}
			expected := map[string]any{
				"id": test.id, "name": name, "email": email, "organization": organization,
				"company_id": expectedCompany, "role": role, "context": contactContext,
			}
			if !reflect.DeepEqual(structured, expected) {
				t.Fatalf("tool contact = %#v, want %#v", structured, expected)
			}
		})
	}
}
