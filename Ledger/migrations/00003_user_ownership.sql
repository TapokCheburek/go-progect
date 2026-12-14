-- +goose Up
-- Старые записи остаются без владельца. Для новых записей user_id обязателен.
ALTER TABLE budgets ADD COLUMN user_id UUID;
ALTER TABLE budgets ADD CONSTRAINT budgets_owner_required CHECK (user_id IS NOT NULL) NOT VALID;
ALTER TABLE budgets DROP CONSTRAINT budgets_category_key;
ALTER TABLE budgets ADD CONSTRAINT budgets_user_category_key UNIQUE (user_id, category);

ALTER TABLE expenses ADD COLUMN user_id UUID;
ALTER TABLE expenses ADD CONSTRAINT expenses_owner_required CHECK (user_id IS NOT NULL) NOT VALID;
CREATE INDEX expenses_user_category_date_idx ON expenses (user_id, category, date);

-- +goose Down
-- Откат к общим таблицам допустим только до появления личных данных.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM budgets WHERE user_id IS NOT NULL)
        OR EXISTS (SELECT 1 FROM expenses WHERE user_id IS NOT NULL) THEN
        RAISE EXCEPTION 'Cannot remove ownership while personal data exists';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE expenses DROP COLUMN user_id;
ALTER TABLE budgets DROP COLUMN user_id;
ALTER TABLE budgets ADD CONSTRAINT budgets_category_key UNIQUE (category);
