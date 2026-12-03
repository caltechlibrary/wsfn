package wsfn

import (
	"fmt"
	"net/http"
	"path"
	"sort"
	"strings"
)

// This file holds the response headers by path prefix and the remote user
// header for proxied backends (wsfn/DR-0011).

// refusedResponseHeaders are headers a configuration may not set: wsfn sets or
// depends on the first two, and a cookie is not a header policy.
var refusedResponseHeaders = map[string]bool{
	"content-length":   true,
	"content-encoding": true,
	"set-cookie":       true,
}

// refusedRemoteUserHeaders are headers that cannot carry the remote user.
var refusedRemoteUserHeaders = map[string]bool{
	"authorization": true,
	"host":          true,
}

// validateResponseHeaders checks the response_headers table. A bad entry is a
// configuration error (exit 78) that names the prefix and the header.
func validateResponseHeaders(m map[string]map[string]string) error {
	for _, prefix := range sortedKeys(m) {
		if !strings.HasPrefix(prefix, "/") {
			return ConfigError(fmt.Errorf("response_headers: prefix %q must start with a slash", prefix))
		}
		for name, value := range m[prefix] {
			switch {
			case !isToken(name):
				return ConfigError(fmt.Errorf("response_headers %q: %q is not a valid header name", prefix, name))
			case refusedResponseHeaders[strings.ToLower(name)]:
				return ConfigError(fmt.Errorf("response_headers %q: %s cannot be set here", prefix, name))
			case !printableASCII(value):
				return ConfigError(fmt.Errorf("response_headers %q: the value of %s is not printable ASCII", prefix, name))
			}
		}
	}
	return nil
}

// validateRemoteUserHeader checks the remote_user_header setting. Empty is off.
func validateRemoteUserHeader(name string) error {
	if name == "" {
		return nil
	}
	if !isToken(name) {
		return ConfigError(fmt.Errorf("remote_user_header: %q is not a valid header name", name))
	}
	if refusedRemoteUserHeaders[strings.ToLower(name)] {
		return ConfigError(fmt.Errorf("remote_user_header: %s cannot carry the remote user", name))
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// routePath is a request path cleaned and ending in a slash, the form that a
// prefix is compared with (as for access routes, wsfn/DR-0007).
func routePath(p string) string {
	cleaned := path.Clean("/" + p)
	if cleaned != "/" {
		cleaned += "/"
	}
	return cleaned
}

// headersFor returns the headers that apply to a path: every matching prefix
// contributes, and for one header name the longest prefix wins.
func headersFor(m map[string]map[string]string, p string) map[string]string {
	cleaned := routePath(p)
	type winner struct {
		value  string
		length int
	}
	won := map[string]winner{}
	for prefix, headers := range m {
		if !strings.HasSuffix(prefix, "/") {
			prefix += "/"
		}
		if !strings.HasPrefix(cleaned, prefix) {
			continue
		}
		for name, value := range headers {
			key := http.CanonicalHeaderKey(name)
			if w, ok := won[key]; !ok || len(prefix) > w.length {
				won[key] = winner{value, len(prefix)}
			}
		}
	}
	out := make(map[string]string, len(won))
	for k, w := range won {
		out[k] = w.value
	}
	return out
}

// headerWriter sets the configured headers when the response starts, replacing
// a value a handler or a proxied backend already set (Apache's Header always
// set), and so also on an error.
type headerWriter struct {
	http.ResponseWriter
	headers map[string]string
	started bool
}

// start sets the configured headers for a response with the status code. One
// exception, wsfn/DR-0013: a 401 or a 403 that already carries Cache-Control
// no-store keeps it, so a configured Cache-Control never lets a cache store a
// refusal.
func (w *headerWriter) start(code int) {
	if w.started {
		return
	}
	w.started = true
	h := w.ResponseWriter.Header()
	keepNoStore := (code == http.StatusUnauthorized || code == http.StatusForbidden) &&
		strings.Contains(strings.ToLower(h.Get("Cache-Control")), "no-store")
	for name, value := range w.headers {
		if keepNoStore && http.CanonicalHeaderKey(name) == "Cache-Control" {
			continue
		}
		h.Set(name, value)
	}
}

func (w *headerWriter) WriteHeader(code int) {
	w.start(code)
	w.ResponseWriter.WriteHeader(code)
}

func (w *headerWriter) Write(b []byte) (int, error) {
	w.start(http.StatusOK)
	return w.ResponseWriter.Write(b)
}

// Flush lets a streaming backend keep streaming.
func (w *headerWriter) Flush() {
	w.start(http.StatusOK)
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the real writer.
func (w *headerWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// ResponseHeaderRouter adds the headers of the response_headers table to every
// response under their prefixes. An empty table passes through unchanged.
func ResponseHeaderRouter(m map[string]map[string]string, next http.Handler) http.Handler {
	if len(m) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := headersFor(m, r.URL.Path)
		if len(headers) == 0 {
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(&headerWriter{ResponseWriter: w, headers: headers}, r)
	})
}

// RemoteUserRouter makes name the one source of the remote user for the
// backends behind it. Any copy of the header the client sent is removed, with
// the spelling that a CGI or WSGI backend would read as the same variable
// (X_Remote_User for X-Remote-User); then, if the request was authenticated by
// access, the header is set to the username. An empty name passes through
// unchanged, so a site behind another front end that sets the header itself
// keeps working.
func RemoteUserRouter(name string, access *Access, next http.Handler) http.Handler {
	if name == "" {
		return next
	}
	wanted := strings.ToLower(strings.ReplaceAll(name, "_", "-"))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for key := range r.Header {
			if strings.ToLower(strings.ReplaceAll(key, "_", "-")) == wanted {
				delete(r.Header, key)
			}
		}
		// Only a login the access handler has checked counts: credentials on
		// a path that needs none were never verified.
		if access != nil && access.isAccessRoute(r.URL.Path) {
			if user, _, ok := r.BasicAuth(); ok {
				r.Header.Set(name, user)
			}
		}
		next.ServeHTTP(w, r)
	})
}
