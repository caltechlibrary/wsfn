package wsfn

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tests for wsfn/DR-0017: a redirect may be sent with 301 (the default), 302,
// 307 or 308. The CSV file takes the status in a third column, and any columns
// after it are notes for people and other tools, which wsfn never reads, logs
// or serves; the [redirect_status] table sets one for a path in [redirects] or
// in the CSV file.

// ============================================================================
// the CSV file
// ============================================================================

// TestRedirectCSVColumns checks what a row may hold: a path and a destination,
// then an optional status (empty is the default), then anything. Comments,
// empty rows, ragged rows, quoted cells with commas and line breaks, spaces
// around a cell and a path without its slash are all fine. A row whose first
// three cells are empty is an empty row, whatever the notes after them say, so
// a spreadsheet can have separator rows, even with a note on one.
func TestRedirectCSVColumns(t *testing.T) {
	body := "# path, destination, status, notes\n" +
		"/old/,/new/,,moved in the 2026 migration\n" +
		"/maintenance/,/back-soon/,307,\"temporary, remove after the upgrade\"\n" +
		"/gone/,/elsewhere/,302\n" +
		"/perm/,/target/,308,\"a note\nover two lines\",extra,columns\n" +
		"\n" +
		",,,\n" +
		" , ,\n" +
		",,,a note on a row with nothing in the first three columns\n" +
		" , , ,\"a note\nover two lines\",more\n" +
		",\n" +
		",,\n" +
		"short,/there/\n" +
		"  /spaced/  ,  /dest/  , 301 \n" +
		"/hash/,/x/,,#not a comment\n"
	dests, statuses, err := LoadRedirectsWithStatus(writeTemp(t, t.TempDir(), "r.csv", body))
	if err != nil {
		t.Fatal(err)
	}
	wantDests := map[string]string{
		"/old/": "/new/", "/maintenance/": "/back-soon/", "/gone/": "/elsewhere/", "/perm/": "/target/",
		"/short": "/there/", "/spaced/": "/dest/", "/hash/": "/x/",
	}
	if len(dests) != len(wantDests) {
		t.Errorf("expected %d redirects, got %d: %v", len(wantDests), len(dests), dests)
	}
	for k, v := range wantDests {
		if dests[k] != v {
			t.Errorf("%s: expected %q, got %q", k, v, dests[k])
		}
	}
	// Only a status that a row gave is here; the rest are the default.
	wantStatuses := map[string]int{"/maintenance/": 307, "/gone/": 302, "/perm/": 308, "/spaced/": 301}
	if len(statuses) != len(wantStatuses) {
		t.Errorf("expected the statuses %v, got %v", wantStatuses, statuses)
	}
	for k, v := range wantStatuses {
		if statuses[k] != v {
			t.Errorf("%s: expected status %d, got %d", k, v, statuses[k])
		}
	}
	// LoadRedirects keeps answering with the destinations.
	m, err := LoadRedirects(writeTemp(t, t.TempDir(), "r.csv", body))
	if err != nil || len(m) != len(wantDests) || m["/old/"] != "/new/" {
		t.Errorf("LoadRedirects: expected the destinations, got %v (%v)", m, err)
	}
}

// TestRedirectCSVErrorsNameTheLine checks each bad row is an error (exit 78)
// that names the file and the line, counted in lines of the file, so a cell
// that spans lines does not throw the count off.
func TestRedirectCSVErrorsNameTheLine(t *testing.T) {
	tests := []struct {
		name, body string
		lines      []string // each must be in the message
	}{
		{"a status that is not allowed", "/a/,/b/\n/c/,/d/,303\n", []string{"line 2", "303"}},
		{"a word for a status", "/a/,/b/,permanent\n", []string{"line 1", "permanent"}},
		{"a letter O for a zero", "/a/,/b/,3O1\n", []string{"line 1", "3O1"}},
		{"a plus sign", "/a/,/b/,+307\n", []string{"line 1"}},
		{"a decimal", "/a/,/b/,307.0\n", []string{"line 1"}},
		{"a negative number", "/a/,/b/,-301\n", []string{"line 1"}},
		{"zero", "/a/,/b/,0\n", []string{"line 1"}},
		{"a success code", "/a/,/b/,200\n", []string{"line 1", "200"}},
		{"a number too big to be one", "/a/,/b/,99999999999999999999\n", []string{"line 1"}},
		{"a note where the status goes", "/a/,/b/,moved in the migration\n", []string{"line 1"}},
		{"one column", "/a/,/b/\n\n/c/\n", []string{"line 3"}},
		{"an empty path with a destination", "/a/,/b/\n,/d/\n", []string{"line 2"}},
		{"an empty path with a status", "/a/,/b/\n,,307\n", []string{"line 2"}},
		{"an empty path and destination with a status and notes", "/a/,/b/\n,,302,a note\n", []string{"line 2"}},
		{"an empty path with a destination and notes", "/a/,/b/\n,/d/,,a note\n", []string{"line 2"}},
		{"a blank path", " ,/d/\n", []string{"line 1"}},
		{"an empty destination", "/a/,\n", []string{"line 1"}},
		{"an empty destination with a status", "/a/,,307\n", []string{"line 1"}},
		{"a blank destination", "/a/, ,307\n", []string{"line 1"}},
		{"after a cell that spans lines", "/a/,/b/,,\"note\nspans lines\"\n/c/,/d/,303\n", []string{"line 3"}},
		{"a path twice", "/a/,/b/\n/x/,/y/\n/a/,/c/\n", []string{"line 3", "line 1", "/a/"}},
		{"a path twice, one without the slash", "a/,/b/\n/a/,/c/\n", []string{"line 2", "line 1"}},
		{"a path twice with different statuses", "/a/,/b/,301\n/a/,/b/,307\n", []string{"line 2", "line 1"}},
	}
	dir := t.TempDir()
	for _, tt := range tests {
		p := writeTemp(t, dir, "bad.csv", tt.body)
		for name, load := range map[string]func(string) error{
			"LoadRedirectsWithStatus": func(p string) error { _, _, err := LoadRedirectsWithStatus(p); return err },
			"LoadRedirects":           func(p string) error { _, err := LoadRedirects(p); return err },
		} {
			err := load(p)
			if err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "bad.csv") {
				t.Errorf("%s, %s: expected a configuration error (78) naming the file, got %v", tt.name, name, err)
				continue
			}
			for _, want := range tt.lines {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%s, %s: the error does not say %q: %v", tt.name, name, want, err)
				}
			}
		}
	}
}

// TestRedirectCSVNotesAreNeverRead checks wsfn does not read a note: one that
// looks like a status, a path or a command changes nothing.
func TestRedirectCSVNotesAreNeverRead(t *testing.T) {
	body := "/a/,/b/,,307\n/c/,/d/,302,308,/e/,//evil.example/\n/f/,/g/,,303,\"\n\"\n"
	dests, statuses, err := LoadRedirectsWithStatus(writeTemp(t, t.TempDir(), "r.csv", body))
	if err != nil {
		t.Fatal(err)
	}
	if len(dests) != 3 || dests["/c/"] != "/d/" || len(statuses) != 1 || statuses["/c/"] != 302 {
		t.Errorf("expected only column 3 to be a status: %v %v", dests, statuses)
	}
}

// ============================================================================
// what is sent
// ============================================================================

// TestRedirectRouterSendsItsStatus checks each allowed status reaches the
// browser, with the destination and query as before, for a POST as well, and
// that a redirect with no status is a 301.
func TestRedirectRouterSendsItsStatus(t *testing.T) {
	svc, err := MakeRedirectService(map[string]string{"/a/": "/x/", "/b/": "/x/", "/c/": "/x/", "/d/": "/x/", "/e/": "/x/"})
	if err != nil {
		t.Fatal(err)
	}
	for target, status := range map[string]int{"/a/": 301, "/b/": 302, "/c/": 307, "/d/": 308} {
		if err := svc.SetRedirectStatus(target, status); err != nil {
			t.Fatalf("%s %d: %v", target, status, err)
		}
	}
	h := svc.RedirectRouter(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) }))
	for _, tt := range []struct {
		method, target string
		want           int
	}{
		{"GET", "/a/p?q=1", 301}, {"GET", "/b/p?q=1", 302}, {"GET", "/c/p?q=1", 307}, {"GET", "/d/p?q=1", 308},
		{"GET", "/e/p?q=1", 301}, {"POST", "/c/p?q=1", 307}, {"POST", "/d/p?q=1", 308},
	} {
		rec := do(h, tt.method, tt.target, nil)
		if rec.Code != tt.want || !strings.HasPrefix(rec.Header().Get("Location"), "/x/p?q=1") {
			t.Errorf("%s %s: expected %d to /x/p?q=1, got %d %q", tt.method, tt.target, tt.want, rec.Code, rec.Header().Get("Location"))
		}
	}
	for target, want := range map[string]int{"/a/": 301, "/b/": 302, "/c/": 307, "/d/": 308, "/e/": 301, "/unknown/": 0} {
		if got := svc.Status(target); got != want {
			t.Errorf("Status(%s): expected %d, got %d", target, want, got)
		}
	}
}

// TestSetRedirectStatusIsValidated checks a status that is not a redirect, or a
// path that has none, is refused.
func TestSetRedirectStatusIsValidated(t *testing.T) {
	svc, _ := MakeRedirectService(map[string]string{"/a/": "/x/"})
	for _, status := range []int{0, 200, 300, 303, 304, 305, 306, 309, 404, 410, 500, -301} {
		if err := svc.SetRedirectStatus("/a/", status); err == nil || ExitCode(err) != 78 {
			t.Errorf("status %d: expected a configuration error (78), got %v", status, err)
		}
	}
	if err := svc.SetRedirectStatus("/nothing/", 307); err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "/nothing/") {
		t.Errorf("a path with no redirect: expected a configuration error naming it, got %v", err)
	}
	if svc.Status("/a/") != 301 {
		t.Errorf("a refused status must change nothing, got %d", svc.Status("/a/"))
	}
}

// ============================================================================
// the configuration
// ============================================================================

// TestRedirectStatusTableIsValidated checks [redirect_status] in both formats:
// a path that matches no redirect would leave a temporary redirect permanent
// without a word, so it is refused, as is a status that is not allowed.
func TestRedirectStatusTableIsValidated(t *testing.T) {
	dir := t.TempDir()
	csv := writeTemp(t, dir, "r.csv", "/csv/,/new/\n")
	head := "htdocs = \".\"\nredirects_csv = \"" + csv + "\"\n[redirects]\n\"/old/\" = \"/new/\"\n[redirect_status]\n"
	tests := []struct {
		name, src string
		ok        bool
	}{
		{"a path in [redirects]", head + "\"/old/\" = 307\n", true},
		{"a path in the CSV file", head + "\"/csv/\" = 308\n", true},
		{"all four statuses", head + "\"/old/\" = 301\n\"/csv/\" = 302\n", true},
		{"a path that matches no redirect", head + "\"/typo/\" = 307\n", false},
		{"a path that only starts a redirect", head + "\"/ol\" = 307\n", false},
		{"a status that is not allowed", head + "\"/old/\" = 303\n", false},
		{"a status of 200", head + "\"/old/\" = 200\n", false},
		{"a path without its slash", head + "\"old/\" = 307\n", false},
	}
	for _, tt := range tests {
		err := loadWS(writeConfig(t, "w.toml", tt.src))
		switch {
		case tt.ok && err != nil:
			t.Errorf("%s: expected it to load, got %v", tt.name, err)
		case !tt.ok && (err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "redirect_status")):
			t.Errorf("%s: expected a configuration error (78) naming redirect_status, got %v", tt.name, err)
		}
	}
	js := `{"htdocs": ".", "redirects": {"/old/": "/new/"}, "redirect_status": {"/old/": 307}}`
	if err := loadWS(writeConfig(t, "w.json", js)); err != nil {
		t.Errorf("json: expected it to load, got %v", err)
	}
	js = `{"htdocs": ".", "redirects": {"/old/": "/new/"}, "redirect_status": {"/typo/": 307}}`
	if err := loadWS(writeConfig(t, "w.json", js)); err == nil || ExitCode(err) != 78 {
		t.Errorf("json, a path that matches no redirect: expected a configuration error (78), got %v", err)
	}
}

// TestRedirectStatusPrecedence checks which status a path gets: the
// [redirect_status] table first; else the source that supplied the destination
// that is used, so a CSV status does not follow a destination that the table
// replaced; else 301.
func TestRedirectStatusPrecedence(t *testing.T) {
	csv := writeTemp(t, t.TempDir(), "r.csv", "/a/,/csv-a/,307\n/b/,/csv-b/,302\n/c/,/csv-c/,307\n/d/,/csv-d\n")
	ws := &WebService{
		RedirectsCSV:   csv,
		Redirects:      map[string]string{"/a/": "/table-a/", "/e/": "/table-e/"},
		RedirectStatus: map[string]int{"/c/": 308, "/e/": 302},
	}
	svc, _, err := ws.buildRedirects()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		path, dest string
		status     int
	}{
		{"/a/", "/table-a/", 301}, // the table won the destination, so the CSV's 307 is not used
		{"/b/", "/csv-b/", 302},   // only the CSV
		{"/c/", "/csv-c/", 308},   // redirect_status overrides the CSV's status
		{"/d/", "/csv-d", 301},    // no status anywhere
		{"/e/", "/table-e/", 302}, // redirect_status on a [redirects] path
	} {
		dest, ok := svc.Route(tt.path)
		if !ok || dest != tt.dest || svc.Status(tt.path) != tt.status {
			t.Errorf("%s: expected %s with %d, got %s with %d", tt.path, tt.dest, tt.status, dest, svc.Status(tt.path))
		}
	}
}

// TestRunSendsConfiguredRedirectStatuses runs a server and checks what each
// kind of redirect answers with.
func TestRunSendsConfiguredRedirectStatuses(t *testing.T) {
	csv := writeTemp(t, t.TempDir(), "r.csv", "/csv/,/new/,302\n/plain/,/new/\n/override/,/new/,302,a note\n")
	base := runServer(t, &WebService{
		DocRoot:        t.TempDir(),
		Redirects:      map[string]string{"/old/": "/new/", "/tbl/": "/new/"},
		RedirectsCSV:   csv,
		RedirectStatus: map[string]int{"/tbl/": 308, "/override/": 307},
	})
	for path, want := range map[string]int{"/old/x": 301, "/tbl/x": 308, "/csv/x": 302, "/plain/x": 301, "/override/x": 307} {
		resp, err := noFollow.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want || resp.Header.Get("Location") != "/new/x" {
			t.Errorf("%s: expected %d to /new/x, got %d %q", path, want, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
}

// ============================================================================
// the collision warning
// ============================================================================

// captureLog sends the log to a buffer (lockedBuffer is in route_policy_test.go)
// until the test ends.
func captureLog(t *testing.T) *lockedBuffer {
	t.Helper()
	b := &lockedBuffer{}
	log.SetOutput(b)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return b
}

// TestRedirectCollisionIsWarnedOnce checks a path in both [redirects] and the
// CSV file is reported in the log when the server starts, saying which one is
// used, once: loading and checking the configuration says nothing.
func TestRedirectCollisionIsWarnedOnce(t *testing.T) {
	dir := t.TempDir()
	csv := writeTemp(t, dir, "r.csv", "# a note\n/a/,/csv-a/,307\n/b/,/csv-b/\n")
	cfg := writeTemp(t, dir, "w.toml", "htdocs = \""+dir+"\"\nredirects_csv = \""+csv+"\"\n[redirects]\n\"/a/\" = \"/table-a/\"\n")

	out := captureLog(t)
	ws, err := LoadWebService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "in both") {
		t.Errorf("loading the configuration must not warn: %s", out.String())
	}

	_, collisions, err := ws.buildRedirects()
	if err != nil || len(collisions) != 1 {
		t.Fatalf("expected one collision, got %v (%v)", collisions, err)
	}
	for _, want := range []string{"/a/", "redirects_csv", "line 2", "[redirects]", "/table-a/", "/csv-a/"} {
		if !strings.Contains(collisions[0], want) {
			t.Errorf("the warning does not say %q: %s", want, collisions[0])
		}
	}
	if strings.Contains(collisions[0], "/b/") {
		t.Errorf("a path in one place only is not a collision: %s", collisions[0])
	}

	runServer(t, ws)
	if n := strings.Count(out.String(), "/a/ is in both"); n != 1 {
		t.Errorf("expected the warning once when the server starts, got %d:\n%s", n, out.String())
	}
}

// TestRedirectNoCollisionNoWarning checks a clean configuration is quiet.
func TestRedirectNoCollisionNoWarning(t *testing.T) {
	csv := writeTemp(t, t.TempDir(), "r.csv", "/a/,/x/\n")
	ws := &WebService{RedirectsCSV: csv, Redirects: map[string]string{"/b/": "/y/"}}
	if _, collisions, err := ws.buildRedirects(); err != nil || len(collisions) != 0 {
		t.Errorf("expected no collision, got %v (%v)", collisions, err)
	}
}

// ============================================================================
// the dump
// ============================================================================

// TestRedirectStatusIsKeptByDump checks the setting survives DumpWebService
// and a load: the dump copies field by field, and a field it does not name is
// dropped without a word.
func TestRedirectStatusIsKeptByDump(t *testing.T) {
	for _, ext := range []string{"toml", "json"} {
		ws := &WebService{
			DocRoot:        ".",
			Http:           &Service{Scheme: "http", Host: "localhost", Port: "8000"},
			Redirects:      map[string]string{"/old/": "/new/"},
			RedirectStatus: map[string]int{"/old/": 307},
		}
		p := filepath.Join(t.TempDir(), "web."+ext)
		if err := ws.DumpWebService(p); err != nil {
			t.Fatalf("%s: %v", ext, err)
		}
		got, err := LoadWebService(p)
		if err != nil {
			t.Fatalf("%s: the dumped file does not load: %v", ext, err)
		}
		if got.RedirectStatus["/old/"] != 307 {
			t.Errorf("%s: redirect_status was dropped: %v", ext, got.RedirectStatus)
		}
	}
}
