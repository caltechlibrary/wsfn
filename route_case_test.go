package wsfn

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tests for wsfn/DR-0015: a route in access.routes or access.route_users
// matches a path whatever the case of its letters. On a file system that does
// not tell A from a (macOS and Windows by default) the file server finds
// private/x.txt for /PRIVATE/x.txt, so a route that matched only the exact
// case let that path in without a login. The tests assert on the login
// (401 and 403), never on the file, so they say the same on any file system.

func privateRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"private", "cold"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
		os.WriteFile(filepath.Join(root, d, "x.txt"), []byte(d), 0o644)
	}
	return root
}

// TestAccessRoutesMatchWhateverTheCase checks a login is asked for a path in
// another case than the route, however the route itself is written.
func TestAccessRoutesMatchWhateverTheCase(t *testing.T) {
	tests := []struct{ route, path string }{
		{"/private/", "/PRIVATE/x.txt"},
		{"/private/", "/Private/x.txt"},
		{"/private", "/PRIVATE/x.txt"},        // a route without its slash
		{"/Private/", "/private/x.txt"},       // the route is the one in capitals
		{"/private/", "/public/../PRIVATE/x"}, // a dirty path, then the case
		{"/private/", "/PRIVATE"},             // the directory itself
		{"/private/", "/private/x.txt"},       // unchanged: the exact case
		{"/private/", "/%50RIVATE/x.txt"},     // percent-encoded letter: the server decodes it first
	}
	for _, tt := range tests {
		base := runServer(t, &WebService{DocRoot: privateRoot(t), Access: usersAccess([]string{tt.route}, nil, "alice")})
		if got := status(t, base+tt.path, "", ""); got != 401 {
			t.Errorf("route %q, path %q: expected 401 without a login, got %d", tt.route, tt.path, got)
		}
	}
}

// TestAccessRoutesStillMatchWholeNamesOnly checks matching without case does
// not widen a route to a longer name: /private/ covers /PRIVATE/x and not
// /PRIVATEFOO/x.
func TestAccessRoutesStillMatchWholeNamesOnly(t *testing.T) {
	base := runServer(t, &WebService{DocRoot: privateRoot(t), Access: usersAccess([]string{"/private/"}, nil, "alice")})
	for _, p := range []string{"/PRIVATEFOO/x.txt", "/privatefoo/x.txt", "/other/x.txt"} {
		if got := status(t, base+p, "", ""); got == 401 {
			t.Errorf("%s: a login was asked for, but no route covers it", p)
		}
	}
}

// TestRouteUsersMatchWhateverTheCase checks a list limits a path in another
// case, for a user who can log in and is not on it (403) and for no login
// (401), and that the user names themselves still match with case.
func TestRouteUsersMatchWhateverTheCase(t *testing.T) {
	base := runServer(t, &WebService{DocRoot: privateRoot(t), Access: usersAccess(nil, map[string][]string{
		"/cold/": {"alice"},
	}, "alice", "bob")})
	tests := []struct {
		path, user string
		want       int
	}{
		{"/COLD/x.txt", "bob", 403},
		{"/Cold/x.txt", "bob", 403},
		{"/COLD/x.txt", "", 401},
		{"/cold/x.txt", "bob", 403},
		{"/COLD/x.txt", "alice", 200}, // asserted below only where the file is found
	}
	for _, tt := range tests {
		pass := ""
		if tt.user != "" {
			pass = "secret"
		}
		got := status(t, base+tt.path, tt.user, pass)
		if tt.user == "alice" {
			if got == 401 || got == 403 {
				t.Errorf("%s as alice: she is on the list, but got %d", tt.path, got)
			}
			continue
		}
		if got != tt.want {
			t.Errorf("%s as %q: expected %d, got %d", tt.path, tt.user, tt.want, got)
		}
	}
	if got := status(t, base+"/COLD/x.txt", "Alice", "secret"); got != 401 {
		t.Errorf("a user name still matches with case: Alice is not alice, expected 401, got %d", got)
	}
}

// TestRouteUsersPrefixesThatAreTheSameRouteAreRefused checks two route_users
// prefixes that match the same paths (they differ only in case, or in a
// trailing slash) are a configuration error: with two lists for one route the
// map order would decide who is let in.
func TestRouteUsersPrefixesThatAreTheSameRouteAreRefused(t *testing.T) {
	for name, routeUsers := range map[string]map[string][]string{
		"case":  {"/cold/": {"alice"}, "/Cold/": {"bob"}},
		"slash": {"/cold": {"alice"}, "/cold/": {"bob"}},
		// Neither is in the folded form the check keeps, so a lookup that
		// forgot to fold the second would miss it.
		"neither is lower case": {"/COLD/": {"alice"}, "/Cold/": {"bob"}},
		"slash and case":        {"/COLD": {"alice"}, "/Cold/": {"bob"}},
	} {
		a := usersAccess(nil, routeUsers, "alice", "bob")
		err := a.Validate()
		if err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "route_users") {
			t.Errorf("%s: expected a route_users configuration error (78), got %v", name, err)
		}
	}
	// Different routes stay fine.
	if err := usersAccess(nil, map[string][]string{"/cold/": {"alice"}, "/cold/deep/": {"bob"}}, "alice", "bob").Validate(); err != nil {
		t.Errorf("nested prefixes are different routes: %v", err)
	}
}

// TestRouteUsersLongestPrefixWithoutCase checks the longest prefix still
// decides when the request and the prefixes differ in case.
func TestRouteUsersLongestPrefixWithoutCase(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "tms", "secret"), 0o755)
	os.WriteFile(filepath.Join(root, "tms", "secret", "x.txt"), []byte("s"), 0o644)
	base := runServer(t, &WebService{DocRoot: root, Access: usersAccess(nil, map[string][]string{
		"/tms/":        {"alice", "bob"},
		"/tms/Secret/": {"alice"},
	}, "alice", "bob")})
	if got := status(t, base+"/TMS/SECRET/x.txt", "bob", "secret"); got != 403 {
		t.Errorf("bob is on /tms/ and not on /tms/Secret/, whatever the case: expected 403, got %d", got)
	}
	if got := status(t, base+"/TMS/other.txt", "bob", "secret"); got == 401 || got == 403 {
		t.Errorf("bob is on /tms/, expected to pass the login, got %d", got)
	}
}
