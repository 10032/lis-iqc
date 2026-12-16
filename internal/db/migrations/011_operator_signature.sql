-- +goose Up
ALTER TABLE operators ADD COLUMN signature_blob BLOB;
ALTER TABLE operators ADD COLUMN signature_mime TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE operators DROP COLUMN signature_mime;
ALTER TABLE operators DROP COLUMN signature_blob;
