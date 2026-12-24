-- +goose Up
ALTER TABLE companies DROP CONSTRAINT companies_name_key;
CREATE UNIQUE INDEX companies_name_unique ON companies (lower(name));

-- +goose Down
DROP INDEX companies_name_unique;
ALTER TABLE companies ADD CONSTRAINT companies_name_key UNIQUE (name);
