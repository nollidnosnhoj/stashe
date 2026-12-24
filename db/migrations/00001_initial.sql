-- +goose Up
-- Adopt existing Stashe databases without replacing their snippets.
CREATE TABLE IF NOT EXISTS snippets (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    language TEXT NOT NULL,
    body TEXT NOT NULL,
    updated TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    star INTEGER NOT NULL DEFAULT 0
);

CREATE VIEW IF NOT EXISTS snippet_list AS
SELECT id, CAST(coalesce(nullif(title, ''), 'Snippet: ' || id) AS TEXT) AS title,
       language, body, updated, star
FROM snippets;

-- +goose Down
DROP VIEW IF EXISTS snippet_list;
DROP TABLE IF EXISTS snippets;
