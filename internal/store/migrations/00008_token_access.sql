-- +goose Up
-- 'mcp' tokens work only for AI tools, which cannot delete anything.
ALTER TABLE api_tokens ADD COLUMN access TEXT NOT NULL DEFAULT 'api' CHECK (access IN ('api', 'mcp'));

-- +goose Down
ALTER TABLE api_tokens DROP COLUMN access;
