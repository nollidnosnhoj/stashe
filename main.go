package main

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"stashe/internal/store"

	"github.com/a-h/templ"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

//go:embed static
var assets embed.FS

var languages = []string{"Text", "Bash", "C", "C++", "CSS", "Dockerfile", "Go", "HTML", "INI", "Java", "JavaScript", "JSON", "Lua", "Markdown", "Nginx", "PowerShell", "Python", "Ruby", "Rust", "SQL", "Terraform", "TOML", "TypeScript", "XML", "YAML"}

const libraryPath = "/snippets"

//go:embed db/migrations/*.sql
var migrations embed.FS

type snippet store.GetSnippetRow

func snippetPath(id int64) string { return fmt.Sprintf("/s/%d", id) }

func (s snippet) path() string { return snippetPath(s.ID) }

func (s snippet) highlight() string {
	if s.Language != "Text" && len(s.Body) <= 100000 {
		if lexer := lexers.Get(strings.ToLower(s.Language)); lexer != nil {
			tokens, err := lexer.Tokenise(nil, s.Body)
			var b strings.Builder
			if err == nil && chromahtml.New(chromahtml.Standalone(false), chromahtml.WithClasses(false)).Format(&b, styles.Get("dracula"), tokens) == nil {
				return b.String()
			}
		}
	}
	// Match Chroma's line wrappers so the viewer can number plain text too.
	var b strings.Builder
	b.WriteString(`<pre><code class="plain">`)
	for line := range strings.SplitAfterSeq(s.Body, "\n") {
		if line != "" {
			b.WriteString("<span>")
			b.WriteString(html.EscapeString(line))
			b.WriteString("</span>")
		}
	}
	b.WriteString("</code></pre>")
	return b.String()
}

func migrate(db *sql.DB) error {
	files, err := fs.Sub(migrations, "db/migrations")
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, files)
	if err != nil {
		return err
	}
	_, err = provider.Up(context.Background())
	return err
}

func openDB(path string) (*sql.DB, error) {
	// Enforce tag cleanup on every connection, including replacement connections.
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	db, err := sql.Open("sqlite", path+separator+"_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate SQLite database: %w", err)
	}
	return db, nil
}

type app struct {
	db      *sql.DB
	queries *store.Queries
}

func newApp(db *sql.DB) app {
	return app{db: db, queries: store.New(db)}
}

func normalizeTag(tag string) string {
	return strings.ToLower(strings.TrimSpace(tag))
}

func parseTags(input string) []string {
	var tags []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(input, ",") {
		tag := normalizeTag(part)
		if tag != "" && !seen[tag] {
			seen[tag] = true
			tags = append(tags, tag)
		}
	}
	return tags
}

func snippetID(r *http.Request) int64 {
	// Invalid IDs cannot match an autoincremented snippet.
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func (a app) routes() http.Handler {
	m := http.NewServeMux()
	if reloadToken != "" {
		registerReload(m)
	}
	m.Handle("GET /static/", http.FileServerFS(assets))
	m.HandleFunc("GET /{$}", a.home)
	m.HandleFunc("POST /{$}", a.save)
	m.HandleFunc("GET /new", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/", http.StatusMovedPermanently) })
	m.HandleFunc("POST /new", a.save)
	m.HandleFunc("GET "+libraryPath, a.listSnippets)
	m.HandleFunc("GET /s/{id}", a.show)
	m.HandleFunc("GET /s/{id}/edit", a.show)
	m.HandleFunc("GET /s/{id}/content", a.show)
	m.HandleFunc("GET /s/{id}/raw", a.show)
	m.HandleFunc("POST /s/{id}/edit", a.save)
	m.HandleFunc("POST /s/{id}/star", a.change)
	m.HandleFunc("POST /s/{id}/delete", a.change)
	protected := http.NewCrossOriginProtection().Handler(m)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		protected.ServeHTTP(w, r)
	})
}

func failed(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Snippet not found", 404)
	} else {
		log.Print(err)
		http.Error(w, "Database error", 500)
	}
	return true
}

func render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := c.Render(r.Context(), w); err != nil {
		log.Print(err)
	}
}

func (a app) home(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	for _, key := range []string{"q", "lang", "tag", "star", "sort", "page"} {
		if q.Has(key) {
			http.Redirect(w, r, libraryPath+"?"+r.URL.RawQuery, http.StatusMovedPermanently)
			return
		}
	}
	a.renderEditor(w, r, snippet{Language: "Text"})
}

func (a app) listSnippets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 || page > 1000000 {
		page = 1
	}
	q.Set("tag", normalizeTag(q.Get("tag")))
	params := store.ListSnippetsParams{
		TagFilter: q.Get("tag"),
		Lang:      q.Get("lang"),
		Search:    q.Get("q"),
		Skip:      int64((page - 1) * 12),
	}
	if q.Get("sort") == "title" {
		params.ByTitle = 1
	}
	if q.Get("star") == "1" {
		params.Favorites = 1
	}
	rows, err := a.queries.ListSnippets(r.Context(), params)
	if failed(w, err) {
		return
	}
	list := make([]snippet, len(rows))
	for i, row := range rows {
		list[i] = snippet(row)
	}
	tags, err := a.queries.ListTags(r.Context())
	if failed(w, err) {
		return
	}
	if filter := params.TagFilter; filter != "" && !slices.Contains(tags, filter) {
		// Keep an obsolete bookmarked filter visible until the user clears it.
		tags = append(tags, filter)
	}
	render(w, r, library(list, tags, q, page))
}

func (a app) renderEditor(w http.ResponseWriter, r *http.Request, s snippet) {
	tags, err := a.queries.ListTags(r.Context())
	if failed(w, err) {
		return
	}
	var recent []store.ListRecentSnippetsRow
	if s.ID == 0 {
		recent, err = a.queries.ListRecentSnippets(r.Context())
		if failed(w, err) {
			return
		}
	}
	render(w, r, editor(s, tags, recent))
}

func (a app) show(w http.ResponseWriter, r *http.Request) {
	row, err := a.queries.GetSnippet(r.Context(), snippetID(r))
	if failed(w, err) {
		return
	}
	s := snippet(row)
	switch r.Pattern {
	case "GET /s/{id}/raw":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, s.Body)
	case "GET /s/{id}/content":
		render(w, r, templ.Raw(s.highlight()))
	case "GET /s/{id}/edit":
		a.renderEditor(w, r, s)
	default:
		render(w, r, detail(s))
	}
}

func (a app) save(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	if r.ParseForm() != nil {
		http.Error(w, "Invalid or oversized form", 400)
		return
	}
	title, lang, body := strings.TrimSpace(r.PostForm.Get("title")), r.PostForm.Get("language"), strings.ReplaceAll(r.PostForm.Get("body"), "\r\n", "\n")
	if len([]rune(title)) > 120 || strings.TrimSpace(body) == "" || len(body) > 1<<20 || !slices.Contains(languages, lang) {
		http.Error(w, "Choose a supported language and enter content up to 1 MiB. Optional titles are limited to 120 characters.", 400)
		return
	}
	tagInput := r.PostForm.Get("tags")
	if len([]rune(tagInput)) > 512 || strings.ContainsAny(tagInput, "\x00\r\n") {
		http.Error(w, "Use a single line of tags up to 512 characters.", 400)
		return
	}
	s := snippet{ID: snippetID(r), Title: title, Language: lang, Body: body, Hidden: r.PostForm.Get("hidden") == "1"}
	if r.PathValue("id") != "" && s.ID == 0 {
		http.Error(w, "Snippet not found", http.StatusNotFound)
		return
	}
	id, err := a.saveSnippet(r.Context(), s, parseTags(tagInput))
	if !failed(w, err) {
		http.Redirect(w, r, snippetPath(id), 303)
	}
}

func (a app) saveSnippet(ctx context.Context, s snippet, tags []string) (int64, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	queries := a.queries.WithTx(tx)
	var id int64
	if s.ID == 0 {
		id, err = queries.CreateSnippet(ctx, store.CreateSnippetParams{Title: s.Title, Language: s.Language, Body: s.Body, Hidden: s.Hidden})
	} else {
		id, err = queries.UpdateSnippet(ctx, store.UpdateSnippetParams{ID: s.ID, Title: s.Title, Language: s.Language, Body: s.Body, Hidden: s.Hidden})
	}
	if err != nil {
		return 0, err
	}
	if s.ID != 0 {
		if err := queries.ClearTags(ctx, id); err != nil {
			return 0, err
		}
	}
	for _, tag := range tags {
		if err := queries.AddTag(ctx, store.AddTagParams{SnippetID: id, Tag: tag}); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

func (a app) change(w http.ResponseWriter, r *http.Request) {
	query := a.queries.DeleteSnippet
	dest := libraryPath
	if r.Pattern == "POST /s/{id}/star" {
		query = a.queries.ToggleFavorite
		if u, err := url.Parse(r.Referer()); err == nil && u.Host == r.Host && (u.Path == libraryPath || u.Path == "/s/"+r.PathValue("id")) {
			dest = u.RequestURI()
		}
	}
	if _, err := query(r.Context(), snippetID(r)); !failed(w, err) {
		http.Redirect(w, r, dest, 303)
	}
}

func main() {
	path := os.Getenv("DB_PATH")
	if path == "" {
		path = "stashe.db"
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	db, err := openDB(path)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	log.Printf("Stashe listening on %s", addr)
	srv := http.Server{Addr: addr, Handler: newApp(db).routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
