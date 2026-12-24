package main

import (
	"database/sql"
	"path/filepath"
	"testing"

	"stashe/internal/store"
)

func TestAdoptExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	// Freeze the schema from before Goose, independent of future migrations.
	_, err = legacy.Exec(`
		CREATE TABLE snippets (
			id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT NOT NULL,
			language TEXT NOT NULL, body TEXT NOT NULL,
			updated TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
			star INTEGER NOT NULL DEFAULT 0
		);
		CREATE VIEW snippet_list AS
			SELECT id, CAST(coalesce(nullif(title, ''), 'Snippet: ' || id) AS TEXT) AS title,
				language, body, updated, star FROM snippets;
		INSERT INTO snippets (id, title, language, body, star)
			VALUES (42, '', 'Bash', 'echo hello', 1);`)
	legacy.Close()
	if err != nil {
		t.Fatal(err)
	}

	for range 2 {
		db, err := openDB(path)
		if err != nil {
			t.Fatal(err)
		}
		s, err := store.New(db).GetSnippet(t.Context(), 42)
		if err != nil {
			db.Close()
			t.Fatal(err)
		}
		var applied int
		err = db.QueryRow("SELECT count(*) FROM goose_db_version WHERE version_id = 1 AND is_applied = 1").Scan(&applied)
		db.Close()
		if err != nil || applied != 1 {
			t.Fatalf("expected one initial migration, got %d (error %v)", applied, err)
		}
		if s.Title != "Snippet: 42" || s.Language != "Bash" || s.Body != "echo hello" || s.Star != 1 || s.Blurred {
			t.Fatalf("legacy snippet changed: %+v", s)
		}
	}
}
