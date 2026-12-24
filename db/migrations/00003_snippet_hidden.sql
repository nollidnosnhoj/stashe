-- +goose Up
ALTER TABLE snippets ADD COLUMN hidden BOOLEAN NOT NULL DEFAULT FALSE CHECK (hidden IN (0, 1));

DROP VIEW snippet_list;
CREATE VIEW snippet_list AS
SELECT id, CAST(coalesce(nullif(title, ''), 'Snippet: ' || id) AS TEXT) AS title,
       language, body, updated, star, hidden
FROM snippets;

-- +goose Down
DROP VIEW snippet_list;
ALTER TABLE snippets DROP COLUMN hidden;
CREATE VIEW snippet_list AS
SELECT id, CAST(coalesce(nullif(title, ''), 'Snippet: ' || id) AS TEXT) AS title,
       language, body, updated, star
FROM snippets;
