-- +goose Up
CREATE TABLE report_versions (
    user_id UUID PRIMARY KEY,
    version BIGINT NOT NULL
);

-- +goose Down
DROP TABLE report_versions;
