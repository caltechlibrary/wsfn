package wsfn

import (
	"fmt"
	"log"
	"net/http"
	"strings"
)

// This file holds the per-route user lists of the access settings: the
// route_users table (wsfn/DR-0011) and how it changes which paths need a login
// (wsfn/DR-0012).

// accessPrefix is a route as it is compared with a path: with its trailing
// slash and without the case of its letters. A route matches a path whatever
// the case of either (wsfn/DR-0015): a file system that does not tell A from a
// (macOS and Windows by default) finds private/x.txt for /PRIVATE/x.txt, so a
// route that matched only the exact case would let that path in without a
// login. On a file system that does tell them apart the cost is that /Private/
// is protected too, which is the safe side. User names still match with case.
func accessPrefix(route string) string {
	if !strings.HasSuffix(route, "/") {
		route += "/"
	}
	return strings.ToLower(route)
}

// accessPath is a request path as it is compared with accessPrefix: cleaned
// (the file server cleans it after the login check) and in the same case.
func accessPath(p string) string {
	return strings.ToLower(routePath(p))
}

// validateRouteUsers checks the route_users table names users the access file
// has: a typo would lock everyone out of a route (or, for an empty list, admit
// nobody) without a word. Two prefixes that are the same route (they differ in
// case or in a trailing slash) would leave the map order to say whose list
// applies, so they are refused too. A bad entry is a configuration error, exit
// 78.
func (a *Access) validateRouteUsers() error {
	seen := map[string]string{}
	for _, prefix := range sortedKeys(a.RouteUsers) {
		if !strings.HasPrefix(prefix, "/") {
			return ConfigError(fmt.Errorf("access: route_users prefix %q must start with a slash", prefix))
		}
		if other, dup := seen[accessPrefix(prefix)]; dup {
			return ConfigError(fmt.Errorf("access: route_users prefixes %q and %q are the same route (a route matches without regard to case, with or without its trailing slash): keep one", other, prefix))
		}
		seen[accessPrefix(prefix)] = prefix
		list := a.RouteUsers[prefix]
		if len(list) == 0 {
			return ConfigError(fmt.Errorf("access: route_users %q is an empty list, which would admit nobody", prefix))
		}
		for _, user := range list {
			if _, ok := a.Map[user]; !ok {
				return ConfigError(fmt.Errorf("access: route_users %q names %q, who is not in the access file (names match with case)", prefix, user))
			}
		}
	}
	return nil
}

// routeUsersFor returns the users a path is limited to and true when a
// route_users prefix covers it. The longest prefix decides, so a narrower list
// replaces a wider one, and a routes entry (any user) never widens a list.
func (a *Access) routeUsersFor(p string) ([]string, bool) {
	cleaned := accessPath(p)
	var (
		users   []string
		longest = -1
	)
	for prefix, list := range a.RouteUsers {
		prefix = accessPrefix(prefix)
		if strings.HasPrefix(cleaned, prefix) && len(prefix) > longest {
			users, longest = list, len(prefix)
		}
	}
	return users, longest >= 0
}

// authorize checks a request to a path that needs a login. It returns true
// when the request may go on. Otherwise it has written the answer: 401, with
// the challenge, for credentials that are missing or wrong, and 403, with no
// challenge, for a valid login whose user is not on the list of the route. A
// wrong password is never 403, so the status does not say whether a user
// exists.
func (a *Access) authorize(res http.ResponseWriter, req *http.Request) bool {
	if !a.isAccessRoute(req.URL.Path) {
		return true
	}
	username, password, ok := req.BasicAuth()
	if !ok || !a.Login(username, password) {
		res.Header().Set("WWW-Authenticate", basicChallenge(a.AuthName))
		res.Header().Set("Cache-Control", "no-store")
		sendError(res, req, http.StatusUnauthorized, "Unauthorized")
		return false
	}
	a.noteOlderHash(username)
	if users, limited := a.routeUsersFor(req.URL.Path); limited {
		allowed := false
		for _, user := range users {
			if user == username {
				allowed = true
				break
			}
		}
		if !allowed {
			log.Printf("access: %q is not on the list for %s", username, req.URL.Path)
			res.Header().Set("Cache-Control", "no-store")
			sendError(res, req, http.StatusForbidden, "Forbidden")
			return false
		}
	}
	return true
}

// logProtection says, once when the server starts, which paths need a login
// and which are limited to a list, so a site more open than its author meant
// shows it in the log.
func (a *Access) logProtection() {
	if a == nil {
		return
	}
	if len(a.Routes) == 0 && len(a.RouteUsers) == 0 {
		log.Printf("access: every path needs a login")
		return
	}
	var anyUser []string
	for _, route := range a.Routes {
		if route == "/" {
			log.Printf("access: every path needs a login")
		}
		anyUser = append(anyUser, route)
	}
	if len(anyUser) > 0 {
		log.Printf("access: a login is needed under %s", strings.Join(anyUser, ", "))
	}
	for _, prefix := range sortedKeys(a.RouteUsers) {
		log.Printf("access: %s is limited to a list of %d users", prefix, len(a.RouteUsers[prefix]))
	}
}
