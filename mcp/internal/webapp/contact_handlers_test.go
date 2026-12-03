package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestHandleSaveContactCompanySelection(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, method := range []string{"POST", "PUT"} {
		path := "/api/contacts"
		if method == "PUT" {
			path += "/" + testID
		}
		for _, test := range []struct {
			name     string
			field    string
			supplied bool
			want     string
		}{
			{name: "omitted"},
			{name: "null", field: `,"company_id":null`},
			{name: "empty", field: `,"company_id":""`, supplied: true},
			{name: "whitespace", field: `,"company_id":" \t\n "`, supplied: true},
			{name: "UUID", field: `,"company_id":"` + testID + `"`, supplied: true, want: testID},
			{name: "trimmed UUID", field: `,"company_id":" \t` + testID + `\n "`, supplied: true, want: testID},
		} {
			t.Run(method+"/"+test.name, func(t *testing.T) {
				calls := store.contactSaveCalls
				response := request(server, method, path, `{"name":"Contact","status":"confirmed"`+test.field+`}`, cookie, csrf)
				if response.Code != http.StatusOK || store.contactSaveCalls != calls+1 {
					t.Fatalf("save contact: %d %s calls=%d", response.Code, response.Body.String(), store.contactSaveCalls)
				}
				if !test.supplied {
					if store.saved.CompanyID != nil {
						t.Fatal("omitted or null company must remain unspecified")
					}
				} else if store.saved.CompanyID == nil || *store.saved.CompanyID != test.want {
					t.Fatalf("company selection was not normalized: %+v", store.saved)
				}
			})
		}
	}
}

func TestHandleSaveContactRejectsInvalidCompanySelection(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, method := range []string{"POST", "PUT"} {
		path := "/api/contacts"
		if method == "PUT" {
			path += "/" + testID
		}
		for _, test := range []struct {
			name   string
			value  string
			status int
		}{
			{name: "invalid UUID", value: `"not-a-uuid"`, status: http.StatusUnprocessableEntity},
			{name: "UUID suffix", value: `"` + testID + `extra"`, status: http.StatusUnprocessableEntity},
			{name: "embedded NUL", value: `"` + testID + `\u0000"`, status: http.StatusUnprocessableEntity},
			{name: "number", value: `42`, status: http.StatusBadRequest},
			{name: "boolean", value: `true`, status: http.StatusBadRequest},
			{name: "array", value: `[]`, status: http.StatusBadRequest},
			{name: "object", value: `{}`, status: http.StatusBadRequest},
		} {
			t.Run(method+"/"+test.name, func(t *testing.T) {
				response := request(server, method, path, `{"name":"Contact","status":"confirmed","company_id":`+test.value+`}`, cookie, csrf)
				message := "Invalid request body"
				if test.status == http.StatusUnprocessableEntity {
					message = "A company UUID is required"
				}
				var result map[string]string
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if response.Code != test.status || len(result) != 1 || result["error"] != message || store.contactSaveCalls != 0 {
					t.Fatalf("invalid selection reached storage or returned the wrong error: %d %s", response.Code, response.Body.String())
				}
			})
		}
	}
}

func TestHandleSaveContactCompanyErrors(t *testing.T) {
	server, store, _, _ := fixture(t)
	cookie, csrf := login(t, server)
	for _, method := range []string{"POST", "PUT"} {
		path := "/api/contacts"
		if method == "PUT" {
			path += "/" + testID
		}
		for _, test := range []struct {
			name    string
			err     error
			status  int
			message string
		}{
			{name: "unavailable company", err: ErrCompanyUnavailable, status: 422, message: "The selected company is unavailable"},
			{name: "wrapped unavailable company", err: fmt.Errorf("private details: %w", ErrCompanyUnavailable), status: 422, message: "The selected company is unavailable"},
			{name: "missing contact", err: pgx.ErrNoRows, status: 404, message: "Record not found"},
			{name: "database failure", err: errors.New("private database details"), status: 503, message: "Database operation failed. Please try again."},
			{name: "timeout", err: context.DeadlineExceeded, status: 503, message: "Database operation failed. Please try again."},
		} {
			t.Run(method+"/"+test.name, func(t *testing.T) {
				store.err = test.err
				calls := store.contactSaveCalls
				response := request(server, method, path, `{"name":"Contact","status":"confirmed","company_id":"`+testID+`"}`, cookie, csrf)
				var result map[string]string
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if response.Code != test.status || len(result) != 1 || result["error"] != test.message || store.contactSaveCalls != calls+1 {
					t.Fatalf("wrong save error: %d %s", response.Code, response.Body.String())
				}
			})
		}
	}
}
