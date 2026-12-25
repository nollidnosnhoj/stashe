-- name: ListSnippets :many
SELECT id, title, language, CAST(substr(body, 1, 1200) AS TEXT) AS body,
       CAST(date(updated) AS TEXT) AS updated, star, hidden,
       CAST(coalesce((SELECT group_concat(tag, ',') FROM snippet_tags
                      WHERE snippet_id = snippet_list.id), '') AS TEXT) AS tags
FROM snippet_list
CROSS JOIN (SELECT CAST(sqlc.arg(by_title) AS INTEGER) AS by_title)
WHERE (CAST(sqlc.arg(lang) AS TEXT) = '' OR language = sqlc.arg(lang))
  AND (CAST(sqlc.arg(tag_filter) AS TEXT) = '' OR EXISTS (
      SELECT 1 FROM snippet_tags WHERE snippet_id = snippet_list.id AND tag = sqlc.arg(tag_filter)
  ))
  AND star >= sqlc.arg(favorites)
  AND (instr(lower(title), lower(CAST(sqlc.arg(search) AS TEXT)))
       OR instr(lower(body), lower(CAST(sqlc.arg(search) AS TEXT))))
ORDER BY
    CASE WHEN by_title THEN title END COLLATE NOCASE,
    CASE WHEN NOT by_title THEN snippet_list.updated END DESC,
    CASE WHEN by_title THEN id END,
    id DESC
LIMIT 13 OFFSET sqlc.arg(skip);

-- name: ListRecentSnippets :many
SELECT id, title, language, CAST(date(updated) AS TEXT) AS updated, hidden
FROM snippet_list
ORDER BY snippet_list.updated DESC, id DESC
LIMIT 8;

-- name: GetSnippet :one
SELECT id, title, language, body, CAST(date(updated) AS TEXT) AS updated, star, hidden,
       CAST(coalesce((SELECT group_concat(tag, ',') FROM snippet_tags
                      WHERE snippet_id = snippet_list.id), '') AS TEXT) AS tags
FROM snippet_list WHERE id = ?;

-- name: CreateSnippet :one
INSERT INTO snippets (title, language, body, hidden) VALUES (?, ?, ?, ?) RETURNING id;

-- name: UpdateSnippet :one
UPDATE snippets SET title = ?, language = ?, body = ?, hidden = ?, updated = CURRENT_TIMESTAMP
WHERE id = ? RETURNING id;

-- name: ToggleFavorite :one
UPDATE snippets SET star = 1 - star WHERE id = ? RETURNING id;

-- name: DeleteSnippet :one
DELETE FROM snippets WHERE id = ? RETURNING id;

-- name: ListTags :many
SELECT DISTINCT tag FROM snippet_tags ORDER BY tag;

-- name: ClearTags :exec
DELETE FROM snippet_tags WHERE snippet_id = ?;

-- name: AddTag :exec
INSERT INTO snippet_tags (snippet_id, tag) VALUES (?, ?);
