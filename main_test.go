package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestLibrary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { db.Close() }()
	handler := newApp(db).routes()
	request := func(path string, data url.Values, status int) string {
		t.Helper()
		return doRequest(t, handler, path, data, status)
	}
	request("/snippets", nil, 200)
	request("/", url.Values{}, 400)
	body := "\nprint('<script>alert(1)</script>')\n"
	data := url.Values{"title": {"Example"}, "language": {"Python"}, "body": {body}}
	request("/", data, 303)
	db.Close()
	db, err = openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	handler = newApp(db).routes()
	if request("/s/1/raw", nil, 200) != body {
		t.Fatal("raw content changed")
	}
	for _, path := range []string{"/snippets?q=PRINT", "/s/1", "/s/1/edit"} {
		page := request(path, nil, 200)
		if !strings.Contains(page, "Example") || strings.Contains(page, "<script>alert") {
			t.Fatalf("unexpected output at %s", path)
		}
		if path == "/s/1" && !strings.Contains(page, "<span style=") {
			t.Error("missing highlighting")
		}
		if strings.Contains(page, `data-link="/s/1"`) != (path == "/s/1") {
			t.Errorf("unexpected copy link availability at %s", path)
		}
	}
	if strings.Contains(request("/snippets?lang=Go", nil, 200), "Example") {
		t.Error("language filter")
	}
	r := httptest.NewRequest(http.MethodPost, "/s/1/star", nil)
	r.Header.Set("Referer", "http://example.com/snippets?lang=Python&q=PRINT")
	assertRedirect(t, handler, r, http.StatusSeeOther, "/snippets?lang=Python&q=PRINT")
	if !strings.Contains(request("/snippets?star=1", nil, 200), "Example") {
		t.Error("missing favorite")
	}
	data.Set("body", "changed")
	request("/s/1/edit", data, 303)
	if request("/s/1/raw", nil, 200) != "changed" {
		t.Error("edit failed")
	}
	r = httptest.NewRequest(http.MethodPost, "/s/1/delete", nil)
	r.Header.Set("Origin", "https://other.example")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Error("cross origin delete allowed")
	}
	assertRedirect(t, handler, httptest.NewRequest(http.MethodPost, "/s/1/delete", nil), http.StatusSeeOther, "/snippets")
	request("/s/1", nil, 404)

	data.Del("title")
	request("/", data, 303)
	for _, path := range []string{"/s/2", "/snippets?q=Snippet%3A+2"} {
		if !strings.Contains(request(path, nil, 200), "Snippet: 2") {
			t.Errorf("missing generated title at %s", path)
		}
	}
	data.Set("title", "Named")
	request("/s/2/edit", data, 303)
	if !strings.Contains(request("/s/2", nil, 200), "Named") {
		t.Error("could not replace generated title")
	}
	data.Set("title", "  ")
	request("/s/2/edit", data, 303)
	if !strings.Contains(request("/s/2", nil, 200), "Snippet: 2") {
		t.Error("clearing the title did not restore the generated name")
	}
	data.Set("title", "Zulu")
	request("/new", data, 303)
	for path, first := range map[string]string{"/snippets": "Zulu", "/snippets?sort=title": "Snippet: 2"} {
		page := request(path, nil, 200)
		a, b := strings.Index(page, "Zulu"), strings.Index(page, "Snippet: 2")
		if a < 0 || b < 0 || (a < b) != (first == "Zulu") {
			t.Errorf("expected %s first at %s", first, path)
		}
	}
	request("/s/invalid", nil, 404)
}

func TestHighlighters(t *testing.T) {
	for _, lang := range languages {
		if lang != "Text" && !strings.Contains((snippet{Language: lang, Body: "sample"}).highlight(), "<code>") {
			t.Errorf("no lexer for %s", lang)
		}
	}
}

func doRequest(t *testing.T, handler http.Handler, path string, data url.Values, status int) string {
	t.Helper()
	method := "GET"
	if data != nil {
		method = "POST"
	}
	r := httptest.NewRequest(method, path, strings.NewReader(data.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s got %d: %.200s", method, path, w.Code, w.Body.String())
	}
	return w.Body.String()
}

func assertRedirect(t *testing.T, handler http.Handler, r *http.Request, status int, location string) {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if got := w.Header().Get("Location"); w.Code != status || got != location {
		t.Errorf("%s %s got %d with Location %q, want %d with Location %q", r.Method, r.URL, w.Code, got, status, location)
	}
}

func TestHomepageEditor(t *testing.T) {
	db, err := openDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := newApp(db).routes()
	request := func(path string, data url.Values, status int) string {
		t.Helper()
		return doRequest(t, handler, path, data, status)
	}
	page := request("/", nil, 200)
	for _, want := range []string{`x-data="snippetEditor"`, `src="/static/prism.js"`, `name="title"`, `<option selected>Text</option>`, `name="tags"`, `name="body"`, `name="hidden"`, `href="/snippets" aria-label="Snippet library" title="Snippet library"`, `No snippets yet.`} {
		if !strings.Contains(page, want) {
			t.Errorf("homepage is missing %s", want)
		}
	}
	if strings.Contains(page, `aria-label="Search snippets"`) {
		t.Error("the library search belongs on the snippets page")
	}
	if strings.Contains(page, `>Cancel</a>`) || strings.Contains(page, `>Snippet library</a>`) {
		t.Error("the homepage editor should use the library icon and omit Cancel")
	}
	assertRedirect(t, handler, httptest.NewRequest(http.MethodGet, "/new", nil), http.StatusMovedPermanently, "/")
	assertRedirect(t, handler, httptest.NewRequest(http.MethodGet, "/?lang=Text&q=line+one&page=2", nil), http.StatusMovedPermanently, "/snippets?lang=Text&q=line+one&page=2")

	const body = "\n  Pasted <script> & text\n\tlast line\n"
	request("/", url.Values{"language": {"Text"}, "body": {body}, "hidden": {"1"}}, 303)
	if page := request("/s/1/content", nil, 200); !strings.Contains(page, `class="plain"`) || !strings.Contains(page, "Pasted &lt;script&gt; &amp; text") {
		t.Error("expected the revealed snippet to render as escaped plain text")
	}
	if raw := request("/s/1/raw", nil, 200); raw != body {
		t.Errorf("saved text changed: %q", raw)
	}
	if page := request("/s/1/edit", nil, 200); !strings.Contains(page, `<option selected>Text</option>`) || !strings.Contains(page, "Pasted &lt;script&gt; &amp; text") || strings.Contains(page, `id="recent-snippets"`) || strings.Contains(page, `>Cancel</a>`) {
		t.Error("expected the existing plain text editor to load its snippet without the sidebar")
	}

	for range 12 {
		request("/", url.Values{"title": {"Recent <example>"}, "language": {"Python"}, "body": {"print('sidebar sample')"}}, 303)
	}
	if _, err := db.Exec(`UPDATE snippets SET updated = '2099-01-01 00:00:00' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	page = request("/", nil, 200)
	_, sidebar, found := strings.Cut(page, `<aside class="panel" aria-labelledby="recent-snippets">`)
	if !found {
		t.Fatal("homepage is missing the recent snippets sidebar")
	}
	sidebar, _, _ = strings.Cut(sidebar, "</aside>")
	first, second := strings.Index(sidebar, `href="/s/1"`), strings.Index(sidebar, `href="/s/13"`)
	if first < 0 || second < first || strings.Count(sidebar, `href="/s/`) != 8 || strings.Contains(sidebar, `href="/s/2"`) {
		t.Error("expected only the eight most recently updated snippets, newest first")
	}
	if !strings.Contains(sidebar, "Snippet: 1") || !strings.Contains(sidebar, "Recent &lt;example&gt;") || !strings.Contains(sidebar, `>Hidden</span>`) || strings.Contains(page, "sidebar sample") || strings.Contains(page, "Pasted") {
		t.Error("expected the sidebar to show escaped titles and hidden status without snippet bodies")
	}
	if page := request("/snippets?sort=recent", nil, 200); !strings.Contains(page, `action="/snippets"`) || !strings.Contains(page, `href="/snippets?page=2&amp;sort=recent`) || strings.Contains(page, `x-data="snippetEditor"`) {
		t.Error("expected a separate library with search and a link to the next page")
	}
	if page := request("/s/1", nil, 200); !strings.Contains(page, `href="/snippets">← All snippets`) {
		t.Error("the snippet viewer should link to the library")
	}
}

func TestHiddenSnippet(t *testing.T) {
	db, err := openDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := newApp(db).routes()
	request := func(path string, data url.Values, status int) string {
		t.Helper()
		return doRequest(t, handler, path, data, status)
	}
	const checkbox = `name="hidden" value="1"`
	if page := request("/", nil, 200); !strings.Contains(page, checkbox) || strings.Contains(page, checkbox+" checked") {
		t.Fatal("expected an unchecked hide option on a new snippet")
	}

	const body = "private sample <script>alert(1)</script>\n"
	data := url.Values{"language": {"Text"}, "body": {body}, "hidden": {"1"}}
	request("/", data, 303)
	data.Del("hidden")
	data.Set("body", "public sample\n")
	request("/", data, 303)
	if page := request("/snippets", nil, 200); strings.Count(page, `>Hidden</div>`) != 1 || !strings.Contains(page, hiddenSample) || strings.Contains(page, "private sample") || !strings.Contains(page, "public sample") {
		t.Error("expected the library to label the hidden preview and show the public body")
	}
	if page := request("/s/1", nil, 200); !strings.Contains(page, "Reveal snippet") || strings.Contains(page, "private sample") || !strings.Contains(page, hiddenSample) {
		t.Error("expected the snippet page to offer reveal without returning the body")
	}
	if fragment := request("/s/1/content", nil, 200); !strings.Contains(fragment, "private sample &lt;script&gt;alert(1)&lt;/script&gt;") || strings.Contains(fragment, "<script>") {
		t.Error("expected an escaped code fragment when revealing the snippet")
	}
	request("/s/99/content", nil, 404)
	if page := request("/s/1/edit", nil, 200); !strings.Contains(page, checkbox+" checked") {
		t.Error("expected the saved option to be checked in the editor")
	}
	if request("/s/1/raw", nil, 200) != body {
		t.Error("the raw route changed the snippet text")
	}

	data.Set("body", body)
	request("/s/1/edit", data, 303)
	if page := request("/s/1", nil, 200); !strings.Contains(page, "private sample") || strings.Contains(page, "Reveal snippet") {
		t.Error("expected the snippet page to show the content after opting out")
	}
	if page := request("/snippets", nil, 200); !strings.Contains(page, "private sample") || strings.Contains(page, "snippet-placeholder") {
		t.Error("expected the preview to show the content after opting out")
	}
}

func TestTags(t *testing.T) {
	db, err := openDB(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := newApp(db)
	handler := a.routes()
	request := func(path string, data url.Values, status int) string {
		t.Helper()
		return doRequest(t, handler, path, data, status)
	}
	data := url.Values{"title": {"Backup script"}, "language": {"Bash"}, "body": {"echo hello"}, "tags": {"  Docker,home lab, DOCKER, ,c++ "}}
	request("/", data, 303)
	request("/s/1/star", url.Values{}, 303)
	data.Set("title", "Other script")
	data.Set("tags", "docker-compose,home lab")
	request("/", data, 303)
	for _, path := range []string{"/snippets?tag=Docker", "/snippets?tag=docker&star=1&lang=Bash&q=hello", "/s/1"} {
		page := request(path, nil, 200)
		if !strings.Contains(page, "Backup script") || strings.Contains(page, "Other script") || strings.Count(page, "#docker") != 1 || !strings.Contains(page, "tag=c%2B%2B") {
			t.Errorf("incorrect tag results at %s", path)
		}
	}
	if page := request("/s/1", nil, 200); !strings.Contains(page, `href="/snippets?tag=c%2B%2B"`) {
		t.Error("the viewer's tag links should filter the library")
	}
	for _, path := range []string{"/", "/s/1/edit"} {
		page := request(path, nil, 200)
		if !strings.Contains(page, `data-tags="c++,docker,docker-compose,home lab"`) {
			t.Errorf("missing autocomplete suggestions at %s", path)
		}
	}
	if !strings.Contains(request("/s/1/edit", nil, 200), `value="c++,docker,home lab"`) {
		t.Error("missing selected tags in the edit field")
	}
	for _, path := range []string{"/snippets?tag=docker&lang=Go", "/snippets?tag=docker&q=missing", "/snippets?tag=docker-compose&star=1"} {
		if page := request(path, nil, 200); !strings.Contains(page, "No matching snippets") || !strings.Contains(page, `href="/snippets">Clear filters`) {
			t.Errorf("filter failed at %s", path)
		}
	}
	data.Set("tags", "archives")
	request("/s/2/edit", data, 303)
	if strings.Contains(request("/snippets", nil, 200), "docker-compose") {
		t.Error("old tag still present")
	}
	data.Set("tags", "")
	request("/s/2/edit", data, 303)
	if strings.Contains(request("/snippets", nil, 200), "archives") {
		t.Error("tag not cleared")
	}
	request("/s/1/delete", url.Values{}, 303)
	tags, err := a.queries.ListTags(t.Context())
	if err != nil || len(tags) != 0 {
		t.Fatalf("unexpected tags after deletion: %v %v", tags, err)
	}
}

func TestViewerPlainTextLines(t *testing.T) {
	s := snippet{Language: "Text", Body: "first\n\n<script>\nlast"}
	html := s.highlight()
	if strings.Count(html, "<span>") != 4 || !strings.Contains(html, "&lt;script&gt;") {
		t.Fatalf("expected four escaped lines, got %s", html)
	}
}
