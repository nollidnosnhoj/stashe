-- +goose Up
ALTER TABLE snippets ADD COLUMN blurred BOOLEAN NOT NULL DEFAULT FALSE CHECK (blurred IN (0, 1));

DROP VIEW snippet_list;
CREATE VIEW snippet_list AS
SELECT id, CAST(coalesce(nullif(title, ''), 'Snippet: ' || id) AS TEXT) AS title,
       language, body, updated, star, blurred
FROM snippets;

-- +goose Down
DROP VIEW snippet_list;
ALTER TABLE snippets DROP COLUMN blurred;
CREATE VIEW snippet_list AS
SELECT id, CAST(coalesce(nullif(title, ''), 'Snippet: ' || id) AS TEXT) AS title,
       language, body, updated, star
FROM snippets;
