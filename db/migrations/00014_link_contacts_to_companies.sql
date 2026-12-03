-- +goose Up
ALTER TABLE companies
ADD CONSTRAINT companies_account_company_unique UNIQUE (account_id, company_id);

ALTER TABLE contacts
ADD COLUMN company_id UUID;

ALTER TABLE contacts
ADD CONSTRAINT contacts_account_company_fkey
FOREIGN KEY (account_id, company_id)
REFERENCES companies (account_id, company_id)
ON DELETE SET NULL (company_id);

CREATE INDEX contacts_account_company
ON contacts (account_id, company_id);

-- +goose Down
DROP INDEX contacts_account_company;

ALTER TABLE contacts
DROP CONSTRAINT contacts_account_company_fkey;

ALTER TABLE contacts
DROP COLUMN company_id;

ALTER TABLE companies
DROP CONSTRAINT companies_account_company_unique;
