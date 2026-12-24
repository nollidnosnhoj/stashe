-- +goose Up
CREATE TABLE snippet_tags (
    snippet_id INTEGER NOT NULL REFERENCES snippets(id) ON DELETE CASCADE,
    tag TEXT NOT NULL CHECK (tag <> '' AND instr(tag, ',') = 0),
    PRIMARY KEY (snippet_id, tag)
);
CREATE INDEX snippet_tags_by_tag ON snippet_tags (tag, snippet_id);

-- +goose Down
DROP TABLE snippet_tags;
