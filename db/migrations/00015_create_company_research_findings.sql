-- +goose Up
CREATE TABLE company_research_findings (
    finding_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id UUID NOT NULL,
    company_id UUID NOT NULL,
    field TEXT NOT NULL,
    value TEXT NOT NULL
        CHECK (value ~ '[^[:space:]]' AND char_length(value) <= 1000),
    source_url TEXT NOT NULL
        CHECK (source_url ~ '[^[:space:]]' AND octet_length(source_url) <= 2048),
    evidence TEXT NOT NULL
        CHECK (evidence ~ '[^[:space:]]' AND char_length(evidence) <= 500),
    retrieved_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (field <> 'sector' OR char_length(value) <= 200),
    CHECK (field <> 'contact_email' OR octet_length(value) <= 254),
    FOREIGN KEY (account_id, company_id)
        REFERENCES companies (account_id, company_id)
        ON DELETE CASCADE
);

ALTER TABLE company_research_findings
    ADD CONSTRAINT check_fields
    CHECK (field IN ('sector', 'product', 'summary', 'contact_email'));

CREATE INDEX list_company_research_findings
ON company_research_findings (
    account_id,
    company_id,
    created_at DESC,
    finding_id DESC
);
-- +goose Down
DROP TABLE company_research_findings;