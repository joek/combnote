-- +goose Up
-- The name from the login provider stays in the column name.
ALTER TABLE users ADD COLUMN display_name TEXT;
-- Checksum of the profile image, NULL without one. The image itself is a file.
ALTER TABLE users ADD COLUMN avatar TEXT;

-- +goose Down
ALTER TABLE users DROP COLUMN avatar;
ALTER TABLE users DROP COLUMN display_name;
