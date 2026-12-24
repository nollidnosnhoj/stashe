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
	request("/", nil, 200)
	request("/new", url.Values{}, 400)
	body := "\nprint('<script>alert(1)</script>')\n"
	data := url.Values{"title": {"Example"}, "language": {"Python"}, "body": {body}}
	request("/new", data, 303)
	db.Close()
	db, err = openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	handler = newApp(db).routes()
	if request("/s/1/raw", nil, 200) != body {
		t.Fatal("raw content changed")
	}
	for _, path := range []string{"/?q=PRINT", "/s/1", "/s/1/edit"} {
		page := request(path, nil, 200)
		if !strings.Contains(page, "Example") || strings.Contains(page, "<script>alert") {
			t.Fatalf("unexpected output at %s", path)
		}
		if path == "/s/1" && !strings.Contains(page, "<span style=") {
			t.Error("missing highlighting")
		}
	}
	if strings.Contains(request("/?lang=Go", nil, 200), "Example") {
		t.Error("language filter")
	}
	request("/s/1/star", url.Values{}, 303)
	if !strings.Contains(request("/?star=1", nil, 200), "Example") {
		t.Error("missing favorite")
	}
	data.Set("body", "changed")
	request("/s/1/edit", data, 303)
	if request("/s/1/raw", nil, 200) != "changed" {
		t.Error("edit failed")
	}
	r := httptest.NewRequest(http.MethodPost, "/s/1/delete", nil)
	r.Header.Set("Origin", "https://other.example")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Error("cross origin delete allowed")
	}
	request("/s/1/delete", url.Values{}, 303)
	request("/s/1", nil, 404)

	data.Del("title")
	request("/new", data, 303)
	for _, path := range []string{"/s/2", "/?q=Snippet%3A+2"} {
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
	for path, first := range map[string]string{"/": "Zulu", "/?sort=title": "Snippet: 2"} {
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

func TestSnippetBlur(t *testing.T) {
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
	const checkbox = `name="blurred" value="1"`
	if page := request("/new", nil, 200); !strings.Contains(page, checkbox) || strings.Contains(page, checkbox+" checked") {
		t.Fatal("expected an unchecked blur option on a new snippet")
	}

	const body = "recording sample\n"
	data := url.Values{"language": {"Text"}, "body": {body}, "blurred": {"1"}}
	request("/new", data, 303)
	data.Del("blurred")
	request("/new", data, 303)
	if page := request("/", nil, 200); strings.Count(page, `class="snippet-code" inert`) != 1 {
		t.Error("expected only the opted-in library preview to be blurred")
	}
	if page := request("/s/1", nil, 200); !strings.Contains(page, `class="code snippet-code" inert`) || !strings.Contains(page, "Reveal snippet") {
		t.Error("expected the snippet page to start blurred with a reveal control")
	}
	if page := request("/s/1/edit", nil, 200); !strings.Contains(page, checkbox+" checked") {
		t.Error("expected the saved option to be checked in the editor")
	}
	if request("/s/1/raw", nil, 200) != body {
		t.Error("blur changed raw snippet text")
	}

	request("/s/1/edit", data, 303)
	if page := request("/s/1", nil, 200); strings.Contains(page, `class="code snippet-code" inert`) || strings.Contains(page, "Reveal snippet") {
		t.Error("expected the snippet page to show the content after opting out")
	}
	if page := request("/", nil, 200); strings.Contains(page, `class="snippet-code" inert`) {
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
	request("/new", data, 303)
	request("/s/1/star", url.Values{}, 303)
	data.Set("title", "Other script")
	data.Set("tags", "docker-compose,home lab")
	request("/new", data, 303)
	for _, path := range []string{"/?tag=Docker", "/?tag=docker&star=1&lang=Bash&q=hello", "/s/1"} {
		page := request(path, nil, 200)
		if !strings.Contains(page, "Backup script") || strings.Contains(page, "Other script") || strings.Count(page, "#docker") != 1 || !strings.Contains(page, "tag=c%2B%2B") {
			t.Errorf("incorrect tag results at %s", path)
		}
	}
	for _, path := range []string{"/new", "/s/1/edit"} {
		page := request(path, nil, 200)
		if !strings.Contains(page, `data-tags="c++,docker,docker-compose,home lab"`) {
			t.Errorf("missing autocomplete suggestions at %s", path)
		}
	}
	if !strings.Contains(request("/s/1/edit", nil, 200), `value="c++,docker,home lab"`) {
		t.Error("missing selected tags in the edit field")
	}
	for _, path := range []string{"/?tag=docker&lang=Go", "/?tag=docker&q=missing", "/?tag=docker-compose&star=1"} {
		if !strings.Contains(request(path, nil, 200), "No matching snippets") {
			t.Errorf("filter failed at %s", path)
		}
	}
	data.Set("tags", "archives")
	request("/s/2/edit", data, 303)
	if strings.Contains(request("/", nil, 200), "docker-compose") {
		t.Error("old tag still present")
	}
	data.Set("tags", "")
	request("/s/2/edit", data, 303)
	if strings.Contains(request("/", nil, 200), "archives") {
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
