-- +goose Up
CREATE TABLE companies (
  id          uuid PRIMARY KEY,
  name        varchar(200) NOT NULL UNIQUE,
  description varchar(3000),
  employees   integer NOT NULL,
  registered  boolean NOT NULL,
  type        text NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE companies;
