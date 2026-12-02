package wsfn

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

//
// Cross-Origin Resource Sharing.
//
// CORS is part of the WHATWG Fetch Standard (the CORS protocol, section 3.3;
// it began as a W3C Recommendation in 2014). What it says that shapes this
// file, as read on 2026-12-01 (agents/projects/wsfn/design/cors_notes.md):
//
//   - Access-Control-Allow-Origin holds one origin, "*" or "null". It cannot
//     list several origins and it has no wildcard host such as *.example.org.
//     A server that allows several origins, or every host in a domain, checks
//     the request's Origin against its own list and echoes the origin that
//     matched. That list and the wildcard matching are this file's.
//   - "*" is not allowed in a response to a request with credentials, for
//     Allow-Origin, Allow-Headers, Allow-Methods or Expose-Headers.
//     Allow-Credentials is exactly "true".
//   - "*" in Allow-Headers does not cover Authorization, which must be named.
//   - A preflight succeeds with any 2xx status; 204 is what is sent here.
//   - Access-Control-Max-Age defaults to 5 seconds; browsers cap it (Firefox
//     24 hours, Chromium 2 hours).
//   - A response that depends on the Origin request header should say so with
//     Vary: Origin, or a cache can hand one origin's answer to another.
//   - The origin "null" is what any sandboxed page or file has, so it is never
//     allowed here.
//

const (
	// defaultCORSMethods are what a preflight answer allows when the policy
	// names none: what a static file service answers.
	defaultCORSMethods = "GET, HEAD, OPTIONS"
	// defaultCORSHeaders are the request headers a preflight answer allows
	// when the policy names none. Authorization is named because "*" would
	// not cover it.
	defaultCORSHeaders = "Accept, Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization"
)

// DefaultCORSPolicy returns the policy a web service has when none is
// configured: any origin may read what it serves, which is what the
// documentation has always said. Without credentials this is no more than
// the same-origin policy leaves out for public files.
//
// @returns {*CORSPolicy} a policy allowing any origin
// @example
//
//	handler := wsfn.DefaultCORSPolicy().Handler(mux)
func DefaultCORSPolicy() *CORSPolicy {
	return &CORSPolicy{Origins: []string{"*"}}
}

// allowedOrigins returns every origin entry of the policy, Origin first.
func (c *CORSPolicy) allowedOrigins() []string {
	var list []string
	if c.Origin != "" {
		list = append(list, c.Origin)
	}
	return append(list, c.Origins...)
}

// allowedMethods returns the methods of the policy: Methods, else the old
// name Options.
func (c *CORSPolicy) allowedMethods() []string {
	if len(c.Methods) > 0 {
		return c.Methods
	}
	return c.Options
}

// originParts splits an origin, "scheme://host" or "scheme://host:port", into
// its scheme, lower-case host and port. It is not ok for anything that is not
// exactly an http or https origin: a path (even "/"), a query, user
// information, no host.
func originParts(s string) (scheme, host, port string, ok bool) {
	u, err := url.Parse(s)
	if err != nil {
		return "", "", "", false
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Opaque != "" || u.Host == "" ||
		u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", "", "", false
	}
	host = strings.ToLower(u.Hostname())
	if host == "" {
		return "", "", "", false
	}
	return u.Scheme, host, u.Port(), true
}

// parseOriginPattern checks and splits one entry of the allowed origins: an
// origin, or an origin whose host is "*." and a domain of at least two labels
// ("https://*.caltech.edu"). The returned host of a wildcard is the domain,
// without the "*.".
func parseOriginPattern(entry string) (scheme, host, port string, wildcard bool, err error) {
	switch entry {
	case "":
		return "", "", "", false, fmt.Errorf("is empty")
	case "null":
		return "", "", "", false, fmt.Errorf("null is what any sandboxed page or file has, so it is never allowed")
	}
	if !printableASCII(entry) {
		return "", "", "", false, fmt.Errorf("has characters outside ASCII: a browser sends an internationalised host in its punycode form (xn--...), and a header is ASCII, so write it that way")
	}
	scheme, host, port, ok := originParts(entry)
	if !ok {
		return "", "", "", false, fmt.Errorf("is not an origin: expected http or https, a host and an optional port, with no path (e.g. https://app.example.org)")
	}
	if !strings.Contains(host, "*") {
		return scheme, host, port, false, nil
	}
	labels := strings.Split(host, ".")
	if labels[0] != "*" || strings.Contains(strings.Join(labels[1:], "."), "*") {
		return "", "", "", false, fmt.Errorf("has a * that is not the whole leftmost label of the host (e.g. https://*.caltech.edu)")
	}
	rest := labels[1:]
	if len(rest) < 2 {
		return "", "", "", false, fmt.Errorf("is too broad: a * needs a domain of at least two labels after it (e.g. https://*.caltech.edu, not https://*.edu)")
	}
	for _, label := range rest {
		if label == "" {
			return "", "", "", false, fmt.Errorf("has an empty label in its host")
		}
	}
	return scheme, strings.Join(rest, "."), port, true, nil
}

// isToken returns true if s is an HTTP token: what a method or a header name
// is made of. It keeps a comma, a space or a line break out of a header value
// built from the configuration.
func isToken(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("!#$%&'*+-.^_`|~", r):
		default:
			return false
		}
	}
	return true
}

// Validate checks the policy can work and says so as a configuration error
// (exit 78) if not, so a wrong policy is found when the configuration is
// loaded and not by a browser. It needs at least one origin; accepts only
// http and https origins, with an optional "*." wildcard that must be the whole
// leftmost label of a domain of two or more labels; refuses "null"; refuses
// "*" mixed with other origins or combined with credentials; and refuses "*" in
// the headers, methods or exposed headers when credentials are allowed, as the
// Fetch Standard does.
//
// @returns {error} nil, or an error of class ExitConfig saying what is wrong
// @example
//
//	if err := policy.Validate(); err != nil {
//		log.Fatal(err)
//	}
func (c *CORSPolicy) Validate() error {
	if c == nil {
		return nil
	}
	bad := func(format string, a ...interface{}) error {
		return ConfigError(fmt.Errorf("cors: "+format, a...))
	}
	if c.Off {
		return bad("off is only for an entry of cors_routes")
	}
	origins := c.allowedOrigins()
	if len(origins) == 0 {
		return bad("no origin: set origin or origins (origins = [\"*\"] allows any origin)")
	}
	for _, entry := range origins {
		if entry == "*" {
			if len(origins) > 1 {
				return bad("origin \"*\" already allows every origin; remove the other entries")
			}
			if c.AllowCredentials {
				return bad("origin \"*\" cannot be used with allow_credentials; name the origins")
			}
			continue
		}
		if _, _, _, _, err := parseOriginPattern(entry); err != nil {
			return bad("origin %q %s", entry, err)
		}
	}
	for name, list := range map[string][]string{
		"methods": c.Methods, "options": c.Options, "headers": c.Headers, "exposed_headers": c.ExposedHeaders,
	} {
		for _, item := range list {
			if !isToken(item) {
				return bad("%s: %q is not a valid name", name, item)
			}
			if item == "*" && c.AllowCredentials {
				return bad("%s: \"*\" cannot be used with allow_credentials; name them", name)
			}
		}
	}
	if c.MaxAge < 0 {
		return bad("max_age %d is negative", c.MaxAge)
	}
	return nil
}

// MatchOrigin returns true if the policy allows the origin a request names in
// its Origin header. An entry matches on the scheme, host and port together;
// a wildcard entry such as https://*.caltech.edu matches any host that ends in
// ".caltech.edu" with one or more non-empty labels in front (so
// apps.library.caltech.edu matches, caltech.edu itself, evilcaltech.edu and
// caltech.edu.evil.com do not). "*" matches any origin that is an origin. A
// value that is not an origin ("null", a path, user information) never matches.
//
// @param origin {string} the value of the Origin request header
// @returns {bool} true if the origin is allowed
// @example
//
//	policy := &wsfn.CORSPolicy{Origins: []string{"https://*.caltech.edu"}}
//	policy.MatchOrigin("https://apps.library.caltech.edu") // true
//	policy.MatchOrigin("https://evilcaltech.edu")          // false
func (c *CORSPolicy) MatchOrigin(origin string) bool {
	if c == nil {
		return false
	}
	oScheme, oHost, oPort, ok := originParts(origin)
	if !ok {
		return false
	}
	for _, entry := range c.allowedOrigins() {
		if entry == "*" {
			return true
		}
		scheme, host, port, wildcard, err := parseOriginPattern(entry)
		if err != nil || scheme != oScheme || port != oPort {
			continue
		}
		if !wildcard {
			if host == oHost {
				return true
			}
			continue
		}
		suffix := "." + host
		if !strings.HasSuffix(oHost, suffix) {
			continue
		}
		prefix := strings.TrimSuffix(oHost, suffix)
		clean := prefix != ""
		for _, label := range strings.Split(prefix, ".") {
			if label == "" {
				clean = false
			}
		}
		if clean {
			return true
		}
	}
	return false
}

// Handler wraps next with the CORS headers of the policy. An origin that
// matches is echoed in Access-Control-Allow-Origin (or "*" when the policy
// allows any origin), with Access-Control-Allow-Credentials if set and
// Access-Control-Expose-Headers: Content-Location, then any exposed headers the
// policy lists. An origin that does not match gets none
// of these; the request is still answered and the browser refuses it. Vary:
// Origin is added whenever the answer depends on the origin. A preflight (an
// OPTIONS request with Origin and Access-Control-Request-Method) is answered
// here with 204, the allowed methods and headers and the maximum age, and does
// not reach next; any other OPTIONS request does. A nil policy passes
// straight through. Run Validate first.
//
// @param next {http.Handler} the handler to protect
// @returns {http.Handler} a handler that applies the policy
// @example
//
//	handler := (&wsfn.CORSPolicy{Origins: []string{"https://*.caltech.edu"}}).Handler(mux)
func (c *CORSPolicy) Handler(next http.Handler) http.Handler {
	if c == nil {
		return next
	}
	policy := *c
	origins := policy.allowedOrigins()
	anyOrigin := len(origins) == 1 && origins[0] == "*"
	methods, headers := defaultCORSMethods, defaultCORSHeaders
	if m := policy.allowedMethods(); len(m) > 0 {
		methods = strings.Join(m, ", ")
	}
	if len(policy.Headers) > 0 {
		headers = strings.Join(policy.Headers, ", ")
	}
	// Content-Location is always exposed: it is not CORS-safelisted, and a
	// Markdown Web client in a browser needs it to know which file a folder
	// address stands for.
	exposedList := []string{"Content-Location"}
	for _, name := range policy.ExposedHeaders {
		if !strings.EqualFold(name, "Content-Location") {
			exposedList = append(exposedList, name)
		}
	}
	exposed := strings.Join(exposedList, ", ")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		if !anyOrigin {
			h.Add("Vary", "Origin")
		}
		values := r.Header.Values("Origin")
		hasOrigin := len(values) > 0
		allowed, echo := false, ""
		switch {
		case anyOrigin:
			allowed, echo = true, "*"
		case len(values) == 1 && policy.MatchOrigin(values[0]):
			allowed, echo = true, values[0]
		}
		if allowed {
			h.Set("Access-Control-Allow-Origin", echo)
			if policy.AllowCredentials {
				h.Set("Access-Control-Allow-Credentials", "true")
			}
			if exposed != "" {
				h.Set("Access-Control-Expose-Headers", exposed)
			}
		}
		if r.Method == http.MethodOptions && hasOrigin && r.Header.Get("Access-Control-Request-Method") != "" {
			h.Add("Vary", "Access-Control-Request-Method")
			h.Add("Vary", "Access-Control-Request-Headers")
			if allowed {
				h.Set("Access-Control-Allow-Methods", methods)
				h.Set("Access-Control-Allow-Headers", headers)
				if policy.MaxAge > 0 {
					h.Set("Access-Control-Max-Age", strconv.Itoa(policy.MaxAge))
				}
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
