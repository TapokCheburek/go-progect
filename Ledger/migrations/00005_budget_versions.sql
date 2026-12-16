-- +goose Up
CREATE TABLE budget_versions (
    user_id UUID PRIMARY KEY,
    version BIGINT NOT NULL
);

-- +goose Down
DROP TABLE budget_versions;
