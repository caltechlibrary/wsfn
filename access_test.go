package wsfn

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// protectedHandler returns an access handler in front of a handler that says
// it was reached, and a pointer to whether it was.
func protectedHandler(routes ...string) (http.Handler, *bool) {
	a := &Access{AuthType: "basic", Encryption: "argon2id", AuthName: "test", Routes: routes}
	a.UpdateAccess("alice", "secret")
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true; fmt.Fprint(w, "ok") })
	return a.Handler(next), &reached
}

// TestAccessWithoutRoutesProtectsEverything checks an access configuration
// that lists no routes protects every path, as the documentation says. It used
// to protect nothing.
func TestAccessWithoutRoutesProtectsEverything(t *testing.T) {
	for _, target := range []string{"/", "/index.html", "/anything/at/all"} {
		h, reached := protectedHandler()
		if rec := do(h, "GET", target, nil); rec.Code != 401 || *reached {
			t.Errorf("%s: expected 401 without a login and the handler not reached, got %d reached=%t", target, rec.Code, *reached)
		}
		h, reached = protectedHandler()
		req := httptest.NewRequest("GET", target, nil)
		req.SetBasicAuth("alice", "secret")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 || !*reached {
			t.Errorf("%s: expected a good login through, got %d reached=%t", target, rec.Code, *reached)
		}
	}
}

// TestAccessRoutesMatchTheCleanPath checks a protected route cannot be reached
// by a path that is the same file once cleaned. The file server cleans the
// path after the login check, so /public/../private/x serves /private/x.
func TestAccessRoutesMatchTheCleanPath(t *testing.T) {
	refused := []string{
		"/private/x", "/private/", "/private",
		"/public/../private/x", "/./private/x", "//private/x", "/private/../private/x",
		"/private/./x", "/%2e%2e/private/x", "/public/%2e%2e/private/x", "/a/b/../../private/x",
	}
	for _, target := range refused {
		h, reached := protectedHandler("/private/")
		rec := do(h, "GET", target, nil)
		if rec.Code != 401 || *reached {
			t.Errorf("%s: expected 401 and the handler not reached, got %d reached=%t", target, rec.Code, *reached)
		}
	}
	for _, target := range []string{"/public/x", "/privatefoo/x", "/", "/private-notes", "/public/../public/x"} {
		h, reached := protectedHandler("/private/")
		rec := do(h, "GET", target, nil)
		if rec.Code != 200 || !*reached {
			t.Errorf("%s: expected an unprotected path to be served, got %d reached=%t", target, rec.Code, *reached)
		}
	}
	// A route written without its trailing slash covers the same paths.
	h, reached := protectedHandler("/private")
	if rec := do(h, "GET", "/private/x", nil); rec.Code != 401 || *reached {
		t.Errorf("route without a slash: expected /private/x to be protected, got %d", rec.Code)
	}
	h, reached = protectedHandler("/private")
	if rec := do(h, "GET", "/privatefoo", nil); rec.Code != 200 || !*reached {
		t.Errorf("route without a slash: expected /privatefoo not to be protected, got %d", rec.Code)
	}
}

// TestRunProtectsTheCleanPath checks the same through the running server, with
// a client that sends the path as written.
func TestRunProtectsTheCleanPath(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{"private/secret.txt": "secret", "public/x.txt": "x"} {
		p := filepath.Join(root, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	a := &Access{AuthType: "basic", Encryption: "argon2id", AuthName: "test", Routes: []string{"/private/"}}
	a.UpdateAccess("alice", "secret")
	base := runServer(t, &WebService{DocRoot: root, Access: a})
	for _, target := range []string{"/private/secret.txt", "/public/../private/secret.txt", "/./private/secret.txt"} {
		req, _ := http.NewRequest("GET", base+target, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Errorf("%s: expected 401 without a login, got %d", target, resp.StatusCode)
		}
	}
}
