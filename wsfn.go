//
// Package wsfn provides a common library of functions and structures for
// working with web services in Caltech Library projects and software.
//
// @author R. S. Doiel, <rsdoiel@caltech.edu>
//
// Copyright (c) 2021, Caltech
// All rights not granted herein are expressly reserved by Caltech
//
// Redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met:
//
// 1. Redistributions of source code must retain the above copyright notice, this list of conditions and the following disclaimer.
//
// 2. Redistributions in binary form must reproduce the above copyright notice, this list of conditions and the following disclaimer in the documentation and/or other materials provided with the distribution.
//
// 3. Neither the name of the copyright holder nor the names of its contributors may be used to endorse or promote products derived from this software without specific prior written permission.
//
// THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
//
package wsfn

import (
	"crypto/tls"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"

	// 3rd Party packages
	"github.com/BurntSushi/toml"
)

// IsDotPath checks to see if a path is requested with a dot file (e.g. docs/.git/* or docs/.htaccess)
func IsDotPath(p string) bool {
	for _, part := range strings.Split(path.Clean(p), "/") {
		if strings.HasPrefix(part, "..") == false && strings.HasPrefix(part, ".") == true && len(part) > 1 {
			return true
		}
	}
	return false
}

// StaticRouter scans the request object to either add a .html extension
// or prevent serving a dot file path
func StaticRouter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// CORS is the CORSPolicy's job, applied once in Run; this router no
		// longer answers any origin with itself.
		// If given a dot file path, send forbidden, whatever the method
		if IsDotPath(r.URL.Path) == true && IsWellKnownFile(r.URL.Path) == false {
			sendError(w, r, http.StatusForbidden, "Forbidden")
			ResponseLogger(r, 403, fmt.Errorf("Forbidden, requested a dot path"))
			return
		}
		// Stop here if its Preflighted OPTIONS request
		if r.Method == "OPTIONS" {
			w.Header().Set("Allow", staticMethods)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		// A gzipped JSON or JavaScript file is sent with Content-Encoding: gzip
		// and the type of the file inside, because the browser undoes the
		// encoding and has to be told what it then has. Any other .gz file is a
		// download and is left alone.
		switch {
		case strings.HasSuffix(r.URL.Path, ".json.gz"):
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Content-Type", "application/json")
		case strings.HasSuffix(r.URL.Path, ".js.gz"):
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Content-Type", "text/javascript")
		}
		// Check to see if we have a *.mjs JavaScript module.
		if ext := path.Ext(r.URL.Path); ext == ".mjs" {
			w.Header().Set("Content-Type", "text/javascript")
		}
		// Check to see if we have a *.wasm file, then make sure
		// we have the correct headers.
		if ext := path.Ext(r.URL.Path); ext == ".wasm" {
			w.Header().Set("Content-Type", "application/wasm")
		}
		// Check to see if we have a JS module file, then make sure
		// we have the correct headers
		if ext := path.Ext(r.URL.Path); (ext == ".mjs") || (ext == ".js") {
			w.Header().Set("Content-Type", "text/javascript")
		}

		// If we make it this far, fall back to the default handler
		next.ServeHTTP(w, r)
	})
}

// wellKnownFiles are the only files served from a .well-known directory.
// The Markdown Web (BonBon) looks for a table of contents and a site settings
// file there.
var wellKnownFiles = map[string]bool{
	"toc.opml":    true,
	"bonbon.json": true,
}

// isACMEToken returns true if s can be the name of an ACME challenge file: 1 to
// 128 letters, digits, '-' and '_' (a Let's Encrypt token is 43 characters of
// base64url). No dot, slash, percent or space, so nothing else can be named.
func isACMEToken(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// IsWellKnownFile returns true if p is one of the few files in a
// .well-known directory that are served even though the dot file guard
// otherwise refuses dot paths: toc.opml and bonbon.json, in /.well-known/ or
// in the .well-known directory of any folder (/a/b/.well-known/toc.opml),
// because a folder of a Markdown Web site may have its own. The path must be
// clean and absolute, and .well-known must be its only dot part: nothing
// under .git/ or another dot directory is exempted, and neither is a second
// .well-known.
//
// @param p {string} a URL path such as /.well-known/toc.opml
// @returns {bool} true only for toc.opml or bonbon.json directly inside a .well-known directory
// @example
//
//	IsWellKnownFile("/docs/.well-known/bonbon.json") // true
//	IsWellKnownFile("/.git/.well-known/toc.opml")    // false
func IsWellKnownFile(p string) bool {
	if !strings.HasPrefix(p, "/") || p != path.Clean(p) {
		return false
	}
	// The ACME HTTP-01 challenge (certbot --webroot, Let's Encrypt): a file
	// named by a token, directly in /.well-known/acme-challenge/ at the top of
	// the site. Only the token file; the directory is not listed.
	if token, ok := strings.CutPrefix(p, "/.well-known/acme-challenge/"); ok {
		return isACMEToken(token)
	}
	dir, name := path.Split(p)
	if !wellKnownFiles[name] {
		return false
	}
	parts := strings.Split(strings.Trim(dir, "/"), "/")
	if parts[len(parts)-1] != ".well-known" {
		return false
	}
	for _, part := range parts[:len(parts)-1] {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

// AcceptsMarkdown returns true if an Accept header value asks for
// text/markdown (with a non-zero quality value).
func AcceptsMarkdown(accept string) bool {
	for _, part := range strings.Split(accept, ",") {
		fields := strings.Split(part, ";")
		if strings.ToLower(strings.TrimSpace(fields[0])) != "text/markdown" {
			continue
		}
		refused := false
		for _, param := range fields[1:] {
			k, v, _ := strings.Cut(strings.TrimSpace(param), "=")
			if strings.ToLower(k) == "q" {
				if q, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && q == 0 {
					refused = true
				}
			}
		}
		if !refused {
			return true
		}
	}
	return false
}

// markdownCandidate maps a request path to the Markdown file that
// could stand in for it ("/" -> "/index.md", "/a.html" -> "/a.md",
// "/a" -> "/a.md"). Returns "" if there is no candidate, e.g. the path
// is already Markdown or some other kind of file.
func markdownCandidate(p string) string {
	switch {
	case strings.HasSuffix(p, "/"):
		return p + "index.md"
	case path.Ext(p) == ".html" || path.Ext(p) == ".htm":
		return strings.TrimSuffix(p, path.Ext(p)) + ".md"
	case path.Ext(p) == "":
		return p + ".md"
	}
	return ""
}

// MarkdownWebRouter adds Markdown Web (https://github.com/scripting/BonBon)
// support. Markdown files are sent as text/markdown, OPML as
// text/x-opml, and when a client sends Accept: text/markdown a request for
// a folder, an .html page or an extensionless path is answered with the
// Markdown file of the same name if there is one. The response carries
// Vary: Accept and a Content-Location naming the file chosen. Dot path
// protection is StaticRouter's job; wrap this with it.
func MarkdownWebRouter(fs http.FileSystem, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			if alt := markdownCandidate(p); alt != "" && !hasDotPrefix(alt) {
				if f, err := fs.Open(alt); err == nil {
					info, serr := f.Stat()
					f.Close()
					if serr == nil && info.Mode().IsRegular() {
						w.Header().Add("Vary", "Accept")
						if AcceptsMarkdown(r.Header.Get("Accept")) {
							// A header is ASCII and a URI reference has no raw
							// spaces or UTF-8: percent-encode the path.
							w.Header().Set("Content-Location", (&url.URL{Path: alt}).EscapedPath())
							r2 := r.Clone(r.Context())
							r2.URL.Path = alt
							r2.URL.RawPath = ""
							r, p = r2, alt
						}
					}
				}
			}
		}
		switch path.Ext(p) {
		case ".md", ".markdown":
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		case ".opml":
			w.Header().Set("Content-Type", "text/x-opml; charset=utf-8")
		}
		next.ServeHTTP(w, r)
	})
}

//
// NOTE: moved from redirects.go into wsfn.go
//

// RedirectService holds our redirect targets in an ordered list
// and a map to our applied routes.
type RedirectService struct {
	// Our map of redirect prefix to target replacement routes
	routes map[string]string
	// The status of the redirects that are not a 301 (wsfn/DR-0017)
	status map[string]int
}

// HasRedirectRoutes returns true if redirects have been defined,
// false if not.
func (r *RedirectService) HasRedirectRoutes() bool {
	if len(r.routes) > 0 {
		return true
	}
	return false
}

// HasRoute returns true if the target route is defined
func (r *RedirectService) HasRoute(key string) bool {
	_, ok := r.routes[key]
	return ok
}

// Route takes a target and returns a destination and bool.
func (r *RedirectService) Route(key string) (string, bool) {
	destination, ok := r.routes[key]
	return destination, ok
}

// LoadRedirects reads a CSV file of redirects and returns
// a map[string]string of from/to static rediects. The columns are the path,
// where it goes and an optional status; LoadRedirectsWithStatus returns the
// statuses too (wsfn/DR-0017).
func LoadRedirects(fName string) (map[string]string, error) {
	dests, _, err := LoadRedirectsWithStatus(fName)
	return dests, err
}


// MakeRedirectService takes a m[string]string of redirects
// and loads it into our service's private routes attribute.
// It returns a new *RedirectService and error
func MakeRedirectService(m map[string]string) (*RedirectService, error) {
	r := new(RedirectService)
	if r.routes == nil {
		r.routes = make(map[string]string)
	}
	for k, v := range m {
		if err := r.AddRedirectRoute(k, v); err != nil {
			return r, err
		}
	}
	return r, nil
}

// AddRedirectRoute takes a target and a destination prefix
// and populates the internal datastructures to handle
// the redirecting target prefix to the destination prefix.
func (r *RedirectService) AddRedirectRoute(target, destination string) error {
	bad := func(format string, a ...interface{}) error {
		return ConfigError(fmt.Errorf("redirects: "+format, a...))
	}
	// Both are paths on this service. The destination goes into a Location
	// header, so it is ASCII (percent-encode anything else), and it is one
	// path: "//host/" would send the browser to another site.
	if !strings.HasPrefix(target, "/") {
		return bad("target %q must start with /", target)
	}
	if !printableASCII(target) {
		return bad("target %q must be printable ASCII (percent-encode other characters)", target)
	}
	if !strings.HasPrefix(destination, "/") || strings.HasPrefix(destination, "//") {
		return bad("destination %q of %q must be a path on this server, starting with a single /", destination, target)
	}
	if !printableASCII(destination) {
		return bad("destination %q of %q must be printable ASCII (percent-encode other characters)", destination, target)
	}
	if r.routes == nil {
		r.routes = make(map[string]string)
	}
	prefixes := []string{}
	for key, _ := range r.routes {
		prefixes = append(prefixes, key)
	}
	sort.Strings(prefixes)
	// Make sure prefix has not been defined and don't collide
	for _, p := range prefixes {
		if strings.HasPrefix(p, target) || strings.HasPrefix(target, p) {
			return bad("targets %q and %q collide", target, p)
		}
	}
	r.routes[target] = destination
	return nil
}

// redirectService makes the RedirectService a configuration describes: the
// redirects_csv file, if there is one, and the [redirects] table, which wins
// when both name the same path. It returns an error of class ExitConfig when
// a redirect cannot work and ExitNoInput when the file is not there.
func (w *WebService) redirectService() (*RedirectService, error) {
	svc, _, err := w.buildRedirects()
	return svc, err
}

// RedirectRouter handles redirect requests before passing on to the
// handler.
func (r *RedirectService) RedirectRouter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		// Do we have a redirect prefix in r.URL.Path
		for target, destination := range r.routes {
			if strings.HasPrefix(req.URL.Path, target) {
				// Clone our existing Request URL ...
				u, _ := url.Parse(req.URL.String())
				// Calculate a new path
				p := strings.TrimPrefix(u.Path, target)
				// Update our new path. path.Join cleans, so it drops a
				// trailing slash: put it back, or /old/ would go to /new and
				// cost a second redirect to /new/.
				dest := path.Join(destination, p)
				if strings.HasSuffix(u.Path, "/") && !strings.HasSuffix(dest, "/") {
					dest += "/"
				}
				u.Path, u.RawPath = dest, ""
				log.Printf("Redirecting %q to %q", req.URL.String(), u.String())
				// Send our redirect on its way!
				http.Redirect(w, req, u.String(), r.Status(target))
				return
			}
		}
		// If we make it this far, fall back to the default handler
		next.ServeHTTP(w, req)
	})
}

//
// NOTE: Reverse Proxy Support
//

// ReverseProxyTarget holds the configuration for a single reverse proxy target
type ReverseProxyTarget struct {
	// TargetURL is the base URL to proxy requests to
	TargetURL *url.URL
	// Proxy is the httputil.ReverseProxy instance for this target
	Proxy *httputil.ReverseProxy
}

// ReverseProxyService manages a collection of reverse proxy routes.
// It follows the same pattern as RedirectService for consistency.
type ReverseProxyService struct {
	// routes maps URL prefixes to their reverse proxy targets
	routes map[string]*ReverseProxyTarget
}

// NewReverseProxyService creates and initializes a new ReverseProxyService
func NewReverseProxyService() *ReverseProxyService {
	rps := new(ReverseProxyService)
	rps.routes = make(map[string]*ReverseProxyTarget)
	return rps
}

// HasReverseProxyRoutes returns true if any reverse proxy routes are configured
func (rps *ReverseProxyService) HasReverseProxyRoutes() bool {
	return len(rps.routes) > 0
}

// AddReverseProxyRoute adds a new reverse proxy route with validation
func (rps *ReverseProxyService) AddReverseProxyRoute(prefix, targetURL string) error {
	// Validate prefix
	if strings.TrimSpace(prefix) == "" {
		return fmt.Errorf("empty prefix not allowed")
	}
	
	// Validate target URL
	if strings.TrimSpace(targetURL) == "" {
		return fmt.Errorf("empty target URL not allowed")
	}
	
	parsedURL, err := url.Parse(targetURL)
	if err != nil {
		return fmt.Errorf("invalid URL %q: %w", targetURL, err)
	}
	
	// Validate scheme - only http and https are supported
	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return fmt.Errorf("unsupported scheme %q, only http and https are supported", parsedURL.Scheme)
	}
	
	// Check for route collisions
	if rps.routes == nil {
		rps.routes = make(map[string]*ReverseProxyTarget)
	}
	
	// Normalize prefix to ensure consistent comparison
	normalizedPrefix := prefix
	if !strings.HasSuffix(normalizedPrefix, "/") {
		normalizedPrefix += "/"
	}
	
	// Check for collisions with existing routes
	for existingPrefix := range rps.routes {
		normalizedExisting := existingPrefix
		if !strings.HasSuffix(normalizedExisting, "/") {
			normalizedExisting += "/"
		}
		
		// Check if one prefix is a prefix of the other
		if strings.HasPrefix(normalizedPrefix, normalizedExisting) || 
		   strings.HasPrefix(normalizedExisting, normalizedPrefix) {
			return fmt.Errorf("route %q collides with existing route %q", prefix, existingPrefix)
		}
	}
	
	// Create the reverse proxy target
	proxy := httputil.NewSingleHostReverseProxy(parsedURL)
	proxy.ErrorHandler = proxyError
	target := &ReverseProxyTarget{
		TargetURL: parsedURL,
		Proxy:     proxy,
	}
	
	// Store the route with the original prefix
	rps.routes[prefix] = target
	return nil
}

// Route returns the ReverseProxyTarget for a given prefix and a boolean indicating if it exists
func (rps *ReverseProxyService) Route(prefix string) (*ReverseProxyTarget, bool) {
	target, ok := rps.routes[prefix]
	return target, ok
}

// UnmarshalTOML implements toml.Unmarshaler to handle reverse_proxy sections
func (rps *ReverseProxyService) UnmarshalTOML(data interface{}) error {
	if rps.routes == nil {
		rps.routes = make(map[string]*ReverseProxyTarget)
	}
	
	// data should be a map[string]interface{} with string values
	if m, ok := data.(map[string]interface{}); ok {
		for prefix, targetURL := range m {
			if urlStr, ok := targetURL.(string); ok {
				if err := rps.AddReverseProxyRoute(prefix, urlStr); err != nil {
					return fmt.Errorf("failed to add reverse proxy route %s -> %s: %w", prefix, urlStr, err)
				}
			}
		}
	}
	return nil
}

// MarshalTOML implements toml.Marshaler to output reverse_proxy as a map
func (rps *ReverseProxyService) MarshalTOML() (interface{}, error) {
	if rps == nil || !rps.HasReverseProxyRoutes() {
		return nil, nil
	}
	
	result := make(map[string]string)
	for prefix, target := range rps.routes {
		result[prefix] = target.TargetURL.String()
	}
	return result, nil
}

// UnmarshalJSON implements json.Unmarshaler to handle reverse_proxy as a map
func (rps *ReverseProxyService) UnmarshalJSON(data []byte) error {
	if rps.routes == nil {
		rps.routes = make(map[string]*ReverseProxyTarget)
	}
	
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("failed to unmarshal reverse_proxy: %w", err)
	}
	
	for prefix, targetURL := range m {
		if err := rps.AddReverseProxyRoute(prefix, targetURL); err != nil {
			return fmt.Errorf("failed to add reverse proxy route %s -> %s: %w", prefix, targetURL, err)
		}
	}
	return nil
}

// MarshalJSON implements json.Marshaler to output reverse_proxy as a map
func (rps *ReverseProxyService) MarshalJSON() ([]byte, error) {
	if rps == nil || !rps.HasReverseProxyRoutes() {
		return []byte("null"), nil
	}
	
	result := make(map[string]string)
	for prefix, target := range rps.routes {
		result[prefix] = target.TargetURL.String()
	}
	return json.Marshal(result)
}

// ReverseProxyRouter returns an http.Handler that proxies requests matching
// configured routes to their respective backends, passing non-matching requests
// to the next handler in the chain.
func (rps *ReverseProxyService) ReverseProxyRouter(next http.Handler) http.Handler {
	if rps == nil || !rps.HasReverseProxyRoutes() {
		return next
	}
	
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		// Find the longest matching prefix
		var longestPrefix string
		var target *ReverseProxyTarget
		
		for prefix, t := range rps.routes {
			if strings.HasPrefix(req.URL.Path, prefix) {
				// Check if this is the longest matching prefix so far
				if len(prefix) > len(longestPrefix) {
					longestPrefix = prefix
					target = t
				}
			}
		}
		
		if target != nil && longestPrefix != "" {
			// Strip the prefix from the path
			remainingPath := strings.TrimPrefix(req.URL.Path, longestPrefix)
			
			// Create new URL with target + remaining path
			targetURL := *target.TargetURL
			newPath := path.Join(targetURL.Path, remainingPath)
			
			// Ensure we don't have double slashes
			newPath = strings.ReplaceAll(newPath, "//", "/")
			
			// Update the target URL with the new path
			targetURL.Path = newPath
			
			// Update the request URL and Host
			req.URL.Path = remainingPath
			// Keep the encoding the client used: RawPath is set only when
			// the path has an encoding that differs from the default
			// (an encoded slash, %2F, is the usual one), and the backend has
			// to see that, not the decoded path. Overwriting it with the
			// decoded path turned /api/one%2Ftwo into /one/two.
			if req.URL.RawPath != "" && strings.HasPrefix(req.URL.RawPath, longestPrefix) {
				req.URL.RawPath = strings.TrimPrefix(req.URL.RawPath, longestPrefix)
			} else {
				req.URL.RawPath = ""
			}
			req.URL.Scheme = targetURL.Scheme
			req.URL.Host = targetURL.Host
			
			// Use the proxy to serve the request
			target.Proxy.ServeHTTP(w, req)
			return
		}
		
		// No matching proxy route, pass to next handler
		next.ServeHTTP(w, req)
	})
}

//
// NOTE: merged from cors.go into wsfn.go
//

// CORSPolicy defines the Cross-Origin Resource Sharing policy of a web
// service. The methods that apply it (Validate, MatchOrigin, Handler) are in
// cors.go, which also says what the Fetch Standard allows.
//
// The Access-Control-Allow-Origin header holds one origin, "*" or "null", so
// a policy that allows several origins, or every host in a domain, is the
// server's list: Origin and Origins name what is allowed, and the handler
// echoes the request's own origin when it matches.
type CORSPolicy struct {
	// Origin is one allowed origin, e.g. "https://app.example.org". It is
	// one more entry of Origins.
	Origin string `json:"origin,omitempty" toml:"origin,omitempty"`
	// Origins are the allowed origins: "https://app.example.org" (scheme,
	// host and port have to match), "https://*.caltech.edu" (any host in the
	// domain, one label or more deep), or "*" (any origin).
	Origins []string `json:"origins,omitempty" toml:"origins,omitempty"`
	// Methods are the methods a preflight answer allows (e.g. GET, POST).
	// The default is GET, HEAD and OPTIONS.
	Methods []string `json:"methods,omitempty" toml:"methods,omitempty"`
	// Options is the old name of Methods, used only when Methods is empty.
	Options []string `json:"options,omitempty" toml:"options,omitempty"`
	// Headers are the request headers a preflight answer allows. "*" does not
	// cover Authorization, which has to be named.
	Headers []string `json:"headers,omitempty" toml:"headers,omitempty"`
	// ExposedHeaders are the response headers a script may read beyond the
	// few it always can (e.g. Content-Location).
	ExposedHeaders []string `json:"exposed_headers,omitempty" toml:"exposed_headers,omitempty"`
	// AllowCredentials sends Access-Control-Allow-Credentials: true to an
	// allowed origin. It needs named origins, headers and methods, not "*".
	AllowCredentials bool `json:"allow_credentials,omitempty" toml:"allow_credentials,omitempty"`
	// MaxAge is how many seconds a browser may cache a preflight answer.
	// Zero leaves the browser's own default (5 seconds).
	MaxAge int `json:"max_age,omitempty" toml:"max_age,omitempty"`
	// Off, for an entry of WebService.CORSRoutes, sends no CORS headers for
	// that prefix and answers no preflight with an allow. It excludes every
	// other field (wsfn/DR-0011).
	Off bool `json:"off,omitempty" toml:"off,omitempty"`
}

//
// NOTE: Merged from access.go into wsfn.go
//

//
// access.go holds authentication related stucts and funcs.
// It includes those functions needed by the web service but
// also some funcs for things like generating/managing content
// of an access.toml file.
//

// Access holds the necessary configuration for doing
// basic auth authentication.
// See https://developer.mozilla.org/en-US/docs/Web/HTTP/Authentication
// using Go's http.Request object.
type Access struct {
	// AuthType (e.g. Basic)
	AuthType string `json:"auth_type" toml:"auth_type"`
	// AuthName (e.g. string describing authorization, e.g. realm in basic auth)
	AuthName string `json:"auth_name" toml:"auth_name"`
	// Encryption is a string describing the encryption used
	// e.g. argon2id, pbkds2, md5 or sha512
	Encryption string `json:"encryption" toml:"encryption"`
	// Map holds a user to secret map. It is usually populated
	// after reading in the users file with LoadAccessTOML() or
	// LoadAccessJSON().
	Map map[string]*Secrets `json:"access" toml:"access"`
	// Routes is a list of URL path prefixes covered by
	// this Access control object.
	Routes []string `json:"routes" toml:"routes"`
	// RouteUsers maps a path prefix to the users who may use it (wsfn/DR-0011).
	// A prefix here needs a login like one in Routes, and a valid login that is
	// not on the list is 403. The longest prefix covering a path decides.
	RouteUsers map[string][]string `json:"route_users,omitempty" toml:"route_users,omitempty"`

	// olderLogged remembers the users already reported as having a hash made
	// with older settings, so the log says it once for each.
	olderLogged sync.Map
}

// noteOlderHash logs, once for each user, that a user who has just logged in
// has a hash made with older settings than a new password gets. The server
// does not write the access file, so it cannot re-hash at login (OWASP's
// advice); this tells the operator to run webaccess update.
func (a *Access) noteOlderHash(username string) {
	if !a.NeedsRehash(username) {
		return
	}
	if _, already := a.olderLogged.LoadOrStore(username, true); !already {
		log.Printf("access: the hash of %q was made with older settings than this version uses; set the password again with webaccess update", username)
	}
}

// Secrets is what is stored for one user: the password hash. If the toml/json
// file functions as the database then this file MUST be kept safe with
// restricted permissions; it is written mode 0600.
type Secrets struct {
	// Hash is the password hash in the PHC string format, which carries its own
	// algorithm, parameters and salt, for example
	//
	//	$argon2id$v=19$m=47104,t=1,p=1$SALT$KEY
	//
	// Earlier versions stored a salt and a key; a file in that format does not
	// load, and each password is set again with webaccess update.
	Hash string `json:"hash,omitempty" toml:"hash,omitempty"`

	// Salt and Key are the old format. They are never used: they are named
	// only so that a file in that format is read far enough for Validate to
	// say to set each password again with webaccess update, instead of the
	// unknown key check (wsfn/DR-0014) refusing it with a vaguer message.
	Salt interface{} `json:"salt,omitempty" toml:"salt,omitempty"`
	Key  interface{} `json:"key,omitempty" toml:"key,omitempty"`
}

// LoadAccess loads a TOML or JSON access file.
func LoadAccess(fName string) (*Access, error) {
	var (
		a   *Access
		err error
	)
	switch {
	case strings.HasSuffix(fName, ".toml"):
		a, err = loadAccessTOML(fName)
	case strings.HasSuffix(fName, ".json"):
		a, err = loadAccessJSON(fName)
	default:
		return nil, UsageError(fmt.Errorf("%q, unsupported format", fName))
	}
	if err != nil {
		return nil, err
	}
	if err = a.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", fName, err)
	}
	return a, nil
}

// Validate checks the access settings can be sent: the realm (auth_name) is
// a label in a WWW-Authenticate header, and an HTTP header is ASCII, so a
// realm with non-ASCII characters or control characters is a configuration
// error (exit 78), not a label that reaches the browser mangled. A nil *Access
// is valid.
//
// @returns {error} nil, or an error of class ExitConfig naming auth_name
// @example
//
//	if err := access.Validate(); err != nil {
//		log.Fatal(err)
//	}
func (a *Access) Validate() error {
	if a == nil {
		return nil
	}
	if !printableASCII(a.AuthName) {
		return ConfigError(fmt.Errorf("access: auth_name %q must be printable ASCII, because it is sent in an HTTP header", a.AuthName))
	}
	switch a.Encryption {
	case "", EncryptionArgon2id, EncryptionPBKDF2:
	case "md5", "sha512":
		return ConfigError(fmt.Errorf("access: encryption %q is no longer supported, because it does not protect passwords: use argon2id (the default) or pbkdf2, and set each password again with webaccess update", a.Encryption))
	default:
		return ConfigError(fmt.Errorf("access: unknown encryption %q: use argon2id (the default) or pbkdf2", a.Encryption))
	}
	// Every user has a hash this version can read, in a fixed order so the
	// message is the same each time.
	users := make([]string, 0, len(a.Map))
	for user := range a.Map {
		users = append(users, user)
	}
	sort.Strings(users)
	for _, user := range users {
		secret := a.Map[user]
		if secret == nil || secret.Hash == "" {
			return ConfigError(fmt.Errorf("access: user %q has no password hash: the file was written by an earlier version, which stored a salt and a key; set each password again with webaccess update", user))
		}
		if _, err := parseHash(secret.Hash); err != nil {
			return ConfigError(fmt.Errorf("access: the hash of user %q cannot be used: %w", user, err))
		}
	}
	return a.validateRouteUsers()
}

// decodeTOMLStrict decodes a TOML file into v and refuses a key that v has no
// field for (wsfn/DR-0014): a misspelled setting such as route_user for
// route_users would otherwise be ignored without a word and leave a path open
// that its author meant to protect. Every unknown key is named, by its full
// path (access.route_user), so one pass fixes them all.
func decodeTOMLStrict(name string, src []byte, v interface{}) error {
	md, err := toml.Decode(string(src), v)
	if err != nil {
		return classifyLoad(fmt.Errorf("%s: %w", name, err))
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, 0, len(undecoded))
		for _, k := range undecoded {
			keys = append(keys, k.String())
		}
		return ConfigError(fmt.Errorf("%s: not a setting: %s (check the spelling; a key the program does not read is refused, not ignored)", name, strings.Join(keys, ", ")))
	}
	return nil
}

// decodeJSONStrict decodes a JSON file into v and refuses a key that v has no
// field for (wsfn/DR-0014). The JSON decoder stops at the first such key. As
// json.Unmarshal does, it also refuses text after the value.
func decodeJSONStrict(name string, src []byte, v interface{}) error {
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil {
		if _, more := dec.Token(); more != io.EOF {
			err = fmt.Errorf("invalid character after top-level value")
		}
	}
	if err != nil {
		return classifyLoad(fmt.Errorf("%s: %w", name, err))
	}
	return nil
}

// loadAccessTOML loads a TOML acces file.
// and returns an Access struct and error.
func loadAccessTOML(accessTOML string) (*Access, error) {
	auth := new(Access)
	src, err := os.ReadFile(accessTOML)
	if err != nil {
		return nil, classifyLoad(err)
	}
	if err := decodeTOMLStrict(accessTOML, src, &auth); err != nil {
		return nil, err
	}
	return auth, nil
}

// loadAccessJSON loads a JSON access file.
// and returns an Access struct and error.
func loadAccessJSON(accessJSON string) (*Access, error) {
	auth := new(Access)
	src, err := os.ReadFile(accessJSON)
	if err != nil {
		return nil, classifyLoad(err)
	}
	if err := decodeJSONStrict(accessJSON, src, &auth); err != nil {
		return nil, err
	}
	return auth, nil
}

// DumpAccess writes a access file.
func (a *Access) DumpAccess(fName string) error {
	switch {
	case strings.HasSuffix(fName, ".toml"):
		return a.dumpAccessTOML(fName)
	case strings.HasSuffix(fName, ".json"):
		return a.dumpAccessJSON(fName)
	default:
		return UsageError(fmt.Errorf("%q, unsupported format", fName))
	}
}

// dumpAccessTOML writes a TOML access file.
func (a *Access) dumpAccessTOML(accessTOML string) error {
	buf := new(bytes.Buffer)
	tomlEncoder := toml.NewEncoder(buf)
	if err := tomlEncoder.Encode(a); err != nil {
		return err
	}
	return classifyWrite(os.WriteFile(accessTOML, buf.Bytes(), 0600))
}

// dumpAccessJSON writes an access.toml file.
func (a *Access) dumpAccessJSON(accessJSON string) error {
	src, err := json.MarshalIndent(a, "", "    ")
	if err != nil {
		return err
	}
	return classifyWrite(os.WriteFile(accessJSON, src, 0600))
}

// UpdateAccess hashes the password with a new salt, using the access file's
// encryption (argon2id unless it says pbkdf2), and stores the hash for the
// username in .Map (creating the map if needed), replacing the user's old one.
// It returns false, and stores nothing, for an encryption this version does not
// support (md5 and sha512 are retired).
func (a *Access) UpdateAccess(username string, password string) bool {
	if a.Map == nil {
		a.Map = make(map[string]*Secrets)
	}
	// Pick the preferred encryption if not set.
	if a.Encryption == "" {
		a.Encryption = "argon2id"
	}
	hash, err := newHash(a.Encryption, password)
	if err != nil {
		return false
	}
	a.Map[username] = &Secrets{Hash: hash}
	return true
}

// RemoveAccess takes an *Access and username and
// deletes the username from .Map
// returns true if delete applied, false if user not found in map
func (a *Access) RemoveAccess(username string) bool {
	if _, ok := a.Map[username]; ok == true {
		delete(a.Map, username)
		return true
	}
	return false
}

// Login accepts username, password and ok boolean.
// Returns true if they match auth's settings false otherwise.
//
// How to choosing an appropriate hash method see
//
// https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html
//
// The password is checked with the algorithm and parameters written in the
// user's own hash, in constant time, so the defaults can be raised without
// locking anyone out (see NeedsRehash). Only argon2id and pbkdf2-sha256 hashes
// are supported; md5 and sha512 were offered by earlier versions and neither
// protected a password.
func (a *Access) Login(username string, password string) bool {
	// Make sure we know about the user, others we can't validate. For a user
	// we do not know, hash the password anyway so the answer takes about as
	// long as it does for one we do.
	u, ok := a.Map[username]
	if !ok || u == nil {
		newHash(a.Encryption, password)
		return false
	}
	return verifyHash(u.Hash, password)
}

// NeedsRehash returns true if a user's hash was made with other settings than
// a new password gets now: another algorithm than the access file's encryption,
// other parameters, or a salt or key of another length. It still logs in; the
// password should be set again with webaccess update so it is stored with the
// current settings, which is how OWASP says to move to a stronger work factor.
// It is false for a user that is not there or whose hash cannot be read.
//
// @param username {string} the user
// @returns {bool} true if the hash is older than the current settings
// @example
//
//	if a.Login(user, password) && a.NeedsRehash(user) {
//		log.Printf("%s: set the password again with webaccess update", user)
//	}
func (a *Access) NeedsRehash(username string) bool {
	u, ok := a.Map[username]
	if !ok || u == nil {
		return false
	}
	return hashNeedsRehash(u.Hash, a.Encryption)
}

// isAccessRoute returns true if a request path is protected. With no routes
// listed everything is. The path is cleaned first, because the file server
// cleans it after this check and /public/../private/x is /private/x. A route
// matches a whole directory name: /private covers /private and /private/x and
// not /privatefoo.
func (a *Access) isAccessRoute(p string) bool {
	// No routes and no route_users: every path needs a login (wsfn/DR-0007).
	// With route_users and no routes only the listed prefixes do, so a site
	// can leave its root open and protect each application (wsfn/DR-0012).
	if len(a.Routes) == 0 && len(a.RouteUsers) == 0 {
		return true
	}
	cleaned := accessPath(p)
	for _, route := range a.Routes {
		if strings.HasPrefix(cleaned, accessPrefix(route)) {
			return true
		}
	}
	_, listed := a.routeUsersFor(p)
	return listed
}

// GetUsername takes an Request object, inspects the headers
// and returns the username if possible, otherwise an error.
func (a *Access) GetUsername(r *http.Request) (string, error) {
	switch a.AuthType {
	case "basic":
		username, _, ok := r.BasicAuth()
		if ok == true {
			return username, nil
		}
		return "", fmt.Errorf("No user info found")
	default:
		return "", fmt.Errorf("Unsupported Auth Type")
	}
}

// Handler takes a handler and returns handler. If
// *Access is null it pass thru unchanged. Otherwise
// it applies the access policy.
func (a *Access) Handler(next http.Handler) http.Handler {
	if a == nil {
		return http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(res, req)
		})
	}
	return http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		if a.authorize(res, req) {
			next.ServeHTTP(res, req)
		}
	})
}

// AccessHandler is a wrapping handler that checks if
// Access.Routes matches the req.URL.Path and if so
// applies access contraints. If *Access is nil then
// it just passes through to the next handler.
func AccessHandler(next http.Handler, a *Access) http.Handler {
	return a.Handler(next)
}

//
// NOTE: merged from defaults.go into wsfn.go
//

// DefaultService is http, port 8000 on localhost.
func DefaultService() *Service {
	h := new(Service)
	h.Scheme = "http"
	h.Host = "localhost"
	h.Port = "8000"
	return h
}

// DefaultWebService setups to listen for http://localhost:8000
// with the htdocs of the current working directory.
func DefaultWebService() *WebService {
	w := new(WebService)
	w.DocRoot = "."
	w.Http = DefaultService()
	w.ReverseProxy = NewReverseProxyService()
	return w
}

// DefaultInit generates a default TOML initialization file.
func DefaultInit() []byte {
	return []byte(`
#
# A TOML file example for configuring **webserver**.
# Comments start with "#"
#

# 
# Setup your document root for the website.
# This must be before the other entries.
#
# It is relative to the current working directory
# unless a path is fully specified. A period or 
# empty string will set it to the current working 
# directory.
htdocs = "htdocs"

#
# If using access restrictions (e.g. basic auth)
# set the file for managing access.
# Uncomment to use.
#
#access_file = "access.toml"

#
# Redirects in a CSV file, one "path,destination,status,notes" row each: the
# path and where it goes, both paths on this server, then an optional status
# (301, 302, 307 or 308) and notes that are never read. See "webserver help
# redirects". Uncomment to use.
#
#redirects_csv = "redirects.csv"

#
# The header that services behind [reverse_proxy] get the logged in user in,
# as Apache sets X-Remote-User with Shibboleth. Any copy the client sends is
# removed. Off by default. See "webserver help reverse_proxy". Uncomment to use.
#
#remote_user_header = "X-Remote-User"

#
# Serve no files at all, for a server that only proxies and redirects. No
# document root is needed, and htdocs is ignored. See "webserver help
# static_website". Uncomment to use.
#
#no_static = true

# Setting up standard http support
[http]
host = "localhost"
port = "8000"
# With an [https] service, send every http request to it (308)
#redirect_to_https = true

# Setting up HTTPS scheme support, uncomment for https support
#[https]
#cert_pem = "etc/certs/cert_pem"
#key_pem = "etc/certs/key_pem"
#host = "localhost"
#port = "8443"

#
# CORS policy: which origins may read what this service serves.
# Without a [cors] section any origin may read (Access-Control-Allow-Origin: *).
# An origin is a scheme, a host and a port. "https://*.caltech.edu" allows
# every host in the domain. See "webserver help cors" and
# https://developer.mozilla.org/en-US/docs/Web/HTTP/CORS
#
# Uncomment to use.
#[cors]
#origins = [ "https://app.example.org", "https://*.caltech.edu" ]
#methods = [ "GET", "POST", "OPTIONS" ]
#headers = [ "Authorization", "Content-Type" ]
#exposed_headers = [ "X-Request-ID" ]
#allow_credentials = false
#max_age = 600

#
# CORS for one path: its own policy, or off = true for none (no CORS headers,
# no preflight allowed). The longest path wins; the rest keeps [cors]. See
# "webserver help cors". Uncomment to use.
#[cors_routes."/api/"]
#off = true

#
# File extensions and the content types they are sent with. The extension
# may be written with or without its dot. See "webserver help content_types".
#
# Uncomment to use.
#[content_types]
#".json" = "application/json"
#".toml" = "text/plain; charset=utf-8"

#
# Redirects (301 unless a status is set below): a path on this server and where
# it goes, also a path on this server. See "webserver help redirects".
#
# Uncomment to use.
#[redirects]
#"/bad-path/" = "/good-path/"
#
# The status of a redirect above, or of a row of the CSV file: 301 (the
# default), 302, 307 or 308. The path must be a redirect's.
#[redirect_status]
#"/bad-path/" = 307

#
# Reverse proxy: a path and the service it is forwarded to.
# See "webserver help reverse_proxy".
#
# Uncomment to use.
#[reverse_proxy]
#"/api/" = "http://localhost:9000/"

#
# Response headers: headers added to every response under a path prefix, the
# longer prefix winning for the same header. See "webserver help response_headers".
#
# Uncomment to use.
#[response_headers."/"]
#"Referrer-Policy" = "same-origin"
#[response_headers."/app/"]
#"Cache-Control" = "no-cache, must-revalidate"

`)
}

//
// NOTE: merged from json.go into wsfn.go
//

// jsonResponse enforces a common JSON response write handling.
// It takes a response writer and request plus a struct that can
// be converted to JSON.
func jsonResponse(w http.ResponseWriter, r *http.Request, data interface{}) {
	src, err := json.MarshalIndent(data, "", "    ")
	if err != nil {
		log.Printf("json marshal error, %s %s", r.URL.Path, err)
		sendError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	w.Header().Add("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(src); err != nil {
		return
	}
	log.Printf("FIXME: Log successful requests here ... %s", r.URL.Path)
}

//
// NOTE: merged from logger.go into wsfn.go
//

// RequestLogger logs the request based on the request object passed into
// it.
func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if len(q) > 0 {
			log.Printf("request Method: %s Path: %s RemoteAddr: %s UserAgent: %s Query: %+v\n", r.Method, r.URL.Path, r.RemoteAddr, r.UserAgent(), q)
		} else {
			log.Printf("request Method: %s Path: %s RemoteAddr: %s UserAgent: %s\n", r.Method, r.URL.Path, r.RemoteAddr, r.UserAgent())
		}
		next.ServeHTTP(w, r)
	})
}

// ResponseLogger logs the response based on a request, status and error
// message
func ResponseLogger(r *http.Request, status int, err error) {
	q := r.URL.Query()
	if len(q) > 0 {
		log.Printf("response Method: %s Path: %s RemoteAddr: %s UserAgent: %s Query: %+v Status: %d, %s %q\n", r.Method, r.URL.Path, r.RemoteAddr, r.UserAgent(), q, status, http.StatusText(status), err)
	} else {
		log.Printf("response Method: %s Path: %s RemoteAddr: %s UserAgent: %s Status: %d, %s %q\n", r.Method, r.URL.Path, r.RemoteAddr, r.UserAgent(), status, http.StatusText(status), err)
	}
}

//
// NOTE: merged from safefilesystem.go into wsfn.go
//

//
// This is loosely based on Go's example of a web server that
// avoids serving dot files.
// See https://golang.org/pkg/net/http/#example_FileServer_dotFileHiding
//

// hasDotPrefix checks a path for containing either ., .. prefixes
// in a path.
func hasDotPrefix(s string) bool {
	parts := strings.Split(s, "/")
	for _, p := range parts {
		if strings.HasPrefix(p, ".") {
			return true
		}
	}
	return false
}

// SafeFile are ones that do NOT have a "." as a prefix
// on the path.
type SafeFile struct {
	http.File
}

// SafeFileSystem is used to hide dot file paths from
// our web services.
type SafeFileSystem struct {
	http.FileSystem
}

// Readdir wraps SafeFile method checks first if we
// have a dot path problem before use http.File.Readdir.
func (sf SafeFile) Readdir(n int) ([]os.FileInfo, error) {
	// Get a raw list of files.
	ls, err := sf.File.Readdir(n)
	if err != nil {
		return nil, err
	}
	infoList := []os.FileInfo{}
	for _, info := range ls {
		if strings.HasPrefix(info.Name(), ".") == false {
			infoList = append(infoList, info)
		}
	}
	return infoList, nil
}

// Open is a wrapper around the Open method of the embedded
// SafeFileSystem. It serves a 403 permision error when name has
// a file or directory who's path parts is a dot file prefix.
func (fs SafeFileSystem) Open(p string) (http.File, error) {
	if hasDotPrefix(p) && IsWellKnownFile(p) == false {
		// If dot file setup to return a 403 response by
		// passing an OS level file permission error
		return nil, os.ErrPermission
	}
	// If we got this fare we can open the file safely.
	fp, err := fs.FileSystem.Open(p)
	if err != nil {
		return nil, err
	}
	return SafeFile{fp}, err
}

///
// SafeFileSystem returns a new safe file system using
// the *WebService.DocRoot as the directory source.
//
// Example usage:
//
// ws := wsfn.LoadTOML("web-service.toml")
// fs, err := ws.SafeFileSystem()
// if err != nil {
//     log.Fatalf("%s\n", err)
// }
// http.Handle("/", http.FileServer(ws.SafeFileSystem()))
// log.Fatal(http.ListenAndService(ws.Http.Hostname(), nil))
//
func (w *WebService) SafeFileSystem() (SafeFileSystem, error) {
	if w.DocRoot == "" {
		w.DocRoot = "."
	}
	if info, err := os.Stat(w.DocRoot); err != nil {
		return SafeFileSystem{}, err
	} else if info.IsDir() == false {
		return SafeFileSystem{}, NoInputError(fmt.Errorf("%q is not a directory", w.DocRoot))
	}
	return SafeFileSystem{http.Dir(w.DocRoot)}, nil
}

//
// MakeSafeFileSystem without a *WebService takes a doc root
// and returns a SafeFileSystem struct.
//
// Example usage:
//
// fs, err := MakeSafeFileSystem("/var/www/htdocs")
// if err != nil {
//     log.Fatalf("%s\n", err)
// }
// http.Handle("/", http.FileServer(fs))
// log.Fatal(http.ListenAndService(":8000", nil))
//
func MakeSafeFileSystem(docRoot string) (SafeFileSystem, error) {
	if docRoot == "" {
		return SafeFileSystem{}, UsageError(fmt.Errorf("document root not set"))
	}
	if info, err := os.Stat(docRoot); err != nil {
		return SafeFileSystem{}, err
	} else if info.IsDir() == false {
		return SafeFileSystem{}, NoInputError(fmt.Errorf("%q is not a directory", docRoot))
	}
	return SafeFileSystem{http.Dir(docRoot)}, nil
}

//
// NOTE: merged from server.go into wsfn.go
//

// WebService describes all the configuration and
// capabilities of running a wsfn based web service.
type WebService struct {
	// This is the document root for static file services
	// If an empty string then assume current working directory.
	DocRoot string `json:"htdocs" toml:"htdocs"`
	// Https describes an Https service
	Https *Service `json:"https,omitempty" toml:"https,omitempty"`
	// Http describes an Http service
	Http *Service `json:"http,omitempty" toml:"http,omitempty"`

	// AccessFile holds a name of an access file to load and
	// populate .Access from.
	AccessFile string `json:"access_file,omitempty" toml:"access_file,omitempty"`

	// Access adds access related features to the service.
	// E.g. BasicAUTH support.
	Access *Access `json:"access,omitempty" toml:"access,omitempty"`

	// CORS describes the CORS policy for the web services
	CORS *CORSPolicy `json:"cors,omitempty" toml:"cors,omitempty"`

	// CORSRoutes maps a path prefix to the CORS policy for everything under
	// it, the longest prefix winning; CORS is the default for the rest
	// (wsfn/DR-0011). An entry with Off set sends no CORS headers.
	CORSRoutes map[string]*CORSPolicy `json:"cors_routes,omitempty" toml:"cors_routes,omitempty"`

	// ContentTypes describes a file extension mapped to a single
	// MimeType.
	ContentTypes map[string]string `json:"content_types,omitempty" toml:"content_types,omitempty"`

	// RedirectsCSV is the filename/path to a CSV file describing
	// redirects.
	RedirectsCSV string `json:"redirects_csv,omitempty" toml:"redirects_csv,omitempty"`

	// Redirects describes a target path to destination path.
	// Normally this is populated by a redirects.csv file.
	Redirects map[string]string `json:"redirects,omitempty" toml:"redirects,omitempty"`

	// RedirectStatus maps the path of a redirect, from Redirects or from the
	// CSV file, to the status it is sent with: 301 (the default), 302, 307 or
	// 308 (wsfn/DR-0017).
	RedirectStatus map[string]int `json:"redirect_status,omitempty" toml:"redirect_status,omitempty"`

	// ReverseProxyService describes the path web paths that are sent
	// to another proxied URL.
	ReverseProxy *ReverseProxyService `json:"reverse_proxy,omitempty" toml:"reverse_proxy,omitempty"`

	// RemoteUserHeader names a request header (e.g. "X-Remote-User") that a
	// proxied backend receives set to the authenticated user, as Apache does
	// with Shibboleth's REMOTE_USER. Empty (the default) leaves proxied
	// requests alone. When set, a copy of the header sent by the client is
	// always removed, so only wsfn can say who the user is (wsfn/DR-0011).
	RemoteUserHeader string `json:"remote_user_header,omitempty" toml:"remote_user_header,omitempty"`

	// ResponseHeaders maps a path prefix to headers added to every response
	// under it, whether wsfn serves a file, proxies or mounts a handler
	// (Apache's Header always set in a Location). A longer prefix wins over a
	// shorter one for the same header (wsfn/DR-0011).
	ResponseHeaders map[string]map[string]string `json:"response_headers,omitempty" toml:"response_headers,omitempty"`

	// NoStatic turns static file serving off, so an empty DocRoot does not
	// publish the working directory. For programs that embed wsfn and serve
	// only their own handlers. With it set DocRoot is ignored and need not
	// exist; a path that no proxy route, redirect or mount takes is 404
	// (wsfn/DR-0011).
	NoStatic bool `json:"no_static,omitempty" toml:"no_static,omitempty"`

	// Mounts are application handlers by path prefix, set in Go by a program
	// that embeds wsfn, so they have no form in a configuration file. They sit
	// behind access control, win over a proxy route and a file of the same
	// path, and get the request as the client sent it (wsfn/DR-0011).
	Mounts map[string]Mount `json:"-" toml:"-"`

	// running holds the servers Run started so Shutdown can stop them.
	running serverSet
}

// Mount is an application handler for a path prefix (see WebService.Mounts).
// CORS is the policy for that handler alone and beats a cors_routes entry; nil
// means the cors_routes entry that covers the prefix, if any, and otherwise no
// CORS headers at all, whatever the policy for what wsfn serves itself: an
// embedding program's API fails closed.
type Mount struct {
	Handler http.Handler
	CORS    *CORSPolicy
}

// Service holds the description needed to startup a service
// e.g. https, http.
type Service struct {
	// Scheme holds the protocol to use, defaults to http if not set.
	Scheme string `json:"scheme,omitempty" toml:"scheme,omitempty"`
	// Host is the hostname to use, if empty "localhost" is assumed"
	Host string `json:"host,omitempty" toml:"host,omitempty"`
	// Port is a string holding the port number to listen on
	// An empty strings defaults port to 8000
	Port string `json:"port,omitempty" toml:"port,omitempty"`
	// CertPEM describes the location of cert.pem used for TLS support
	CertPEM string `json:"cert_pem,omitempty" toml:"cert_pem,omitempty"`
	// KeyPEM describes the location of the key.pem used for TLS support
	KeyPEM string `json:"key_pem,omitempty" toml:"key_pem,omitempty"`
	// RedirectToHTTPS, set on the http service only, makes it answer every
	// request with a redirect to the https service, except the token files of
	// an ACME challenge (wsfn/DR-0016). It needs an https service.
	RedirectToHTTPS bool `json:"redirect_to_https,omitempty" toml:"redirect_to_https,omitempty"`
}

// String renders an URL version of *Service.
func (s *Service) String() string {
	r := []string{}
	if s.Scheme != "" {
		r = append(r, s.Scheme, "://")
	}
	r = append(r, s.Hostname())
	return strings.Join(r, "")
}

// Hostname returns the host and port a *Service listens on, as the address
// net/http wants. A host that is not set is localhost, so a service that gives
// only a port listens on this machine and not on every interface (write
// 0.0.0.0 to listen on every interface); a port that is not set is 8000 for
// http and 8443 for https.
//
// @returns {string} host:port, with an IPv6 address in brackets
// @example
//
//	(&Service{Scheme: "https"}).Hostname() // "localhost:8443"
func (s *Service) Hostname() string {
	host := strings.TrimSuffix(strings.TrimPrefix(s.Host, "["), "]")
	if host == "" {
		host = "localhost"
	}
	port := s.Port
	if port == "" {
		port = "8000"
		if strings.EqualFold(s.Scheme, "https") {
			port = "8443"
		}
	}
	return net.JoinHostPort(host, port)
}

// Validate checks a *Service can listen: the scheme is http or https, the host
// is a name or an address with no space, slash or control character, and the
// port is a number from 0 (any free port) to 65535. A service that cannot is a
// configuration error (exit 78), found when the configuration loads. A nil
// *Service is valid.
//
// @returns {error} nil, or an error of class ExitConfig
// @example
//
//	if err := ws.Http.Validate(); err != nil {
//		log.Fatal(err)
//	}
func (s *Service) Validate() error {
	if s == nil {
		return nil
	}
	bad := func(format string, a ...interface{}) error {
		return ConfigError(fmt.Errorf("service: "+format, a...))
	}
	switch strings.ToLower(s.Scheme) {
	case "", "http", "https":
	default:
		return bad("scheme %q must be http or https", s.Scheme)
	}
	if !printableASCII(s.Host) || strings.ContainsAny(s.Host, " /\\?#@") {
		return bad("host %q is not a host name or address", s.Host)
	}
	if s.Port != "" {
		if n, err := strconv.Atoi(s.Port); err != nil || n < 0 || n > 65535 || strings.TrimSpace(s.Port) != s.Port {
			return bad("port %q must be a number from 0 to 65535", s.Port)
		}
	}
	return nil
}

// LoadWebService loads a configuration file of *WebService
func LoadWebService(setup string) (*WebService, error) {
	var (
		ws  *WebService
		err error
	)

	switch {
	case strings.HasSuffix(setup, ".toml"):
		ws, err = loadWebServiceTOML(setup)
	case strings.HasSuffix(setup, ".json"):
		ws, err = loadWebServiceJSON(setup)
	default:
		err = UsageError(fmt.Errorf("%q, unknown format.", setup))
	}
	if err != nil {
		return nil, err
	}
	if err := ws.CORS.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", setup, err)
	}
	if err := ws.Access.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", setup, err)
	}
	if _, err := ws.redirectService(); err != nil {
		return nil, fmt.Errorf("%s: %w", setup, err)
	}
	if err := validateContentTypes(ws.ContentTypes); err != nil {
		return nil, fmt.Errorf("%s: %w", setup, err)
	}
	if err := validateCORSRoutes(ws.CORSRoutes); err != nil {
		return nil, fmt.Errorf("%s: %w", setup, err)
	}
	if err := validateResponseHeaders(ws.ResponseHeaders); err != nil {
		return nil, fmt.Errorf("%s: %w", setup, err)
	}
	if err := validateRemoteUserHeader(ws.RemoteUserHeader); err != nil {
		return nil, fmt.Errorf("%s: %w", setup, err)
	}
	for _, s := range []*Service{ws.Http, ws.Https} {
		if err := s.Validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", setup, err)
		}
	}
	if err := validateRedirectToHTTPS(ws.Http, ws.Https); err != nil {
		return nil, fmt.Errorf("%s: %w", setup, err)
	}
	// If AccessFile set is set overwrite .Access ...
	if ws.AccessFile != "" {
		ws.Access, err = LoadAccess(ws.AccessFile)
	}
	return ws, err
}

// loadWebServiceTOML loads a *WebService from a TOML file.
func loadWebServiceTOML(setup string) (*WebService, error) {
	src, err := os.ReadFile(setup)
	if err != nil {
		return nil, classifyLoad(err)
	}
	w := new(WebService)
	if err := decodeTOMLStrict(setup, src, &w); err != nil {
		return nil, err
	}
	if w.DocRoot == "" {
		w.DocRoot = "."
	}
	if w.Http != nil {
		w.Http.Scheme = "http"
	}
	if w.Https != nil {
		w.Https.Scheme = "https"
	}
	return w, nil
}

// loadWebServiceJSON loads a *WebService from a JSON file.
func loadWebServiceJSON(setup string) (*WebService, error) {
	src, err := os.ReadFile(setup)
	if err != nil {
		return nil, classifyLoad(err)
	}
	w := new(WebService)
	if err := decodeJSONStrict(setup, src, &w); err != nil {
		return nil, err
	}
	if w.DocRoot == "" {
		w.DocRoot = "."
	}
	if w.Http != nil {
		w.Http.Scheme = "http"
	}
	if w.Https != nil {
		w.Https.Scheme = "https"
	}
	return w, nil
}

// DumpWebService writes a access file.
func (ws *WebService) DumpWebService(fName string) error {
	var (
		access *Access
		err    error
	)
	if ws.AccessFile != "" && ws.Access != nil {
		access = ws.Access
		ws.Access = nil
	}
	switch {
	case strings.HasSuffix(fName, ".toml"):
		err = ws.dumpWebServiceTOML(fName)
	case strings.HasSuffix(fName, ".json"):
		err = ws.dumpWebServiceJSON(fName)
	default:
		err = UsageError(fmt.Errorf("%q, unsupported format", fName))
	}
	if access != nil {
		ws.Access = access
	}
	return err
}

// dumpWebServiceTOML writes a TOML file.
func (ws *WebService) dumpWebServiceTOML(fName string) error {
	// Create a temporary struct that can be properly marshaled by TOML
	// We need to handle ReverseProxyService specially since TOML can't marshal it directly
	type tomlCompatibleWebService struct {
		DocRoot      string            `toml:"htdocs"`
		AccessFile   string            `toml:"access_file,omitempty"`
		Access       *Access           `toml:"access,omitempty"`
		CORS         *CORSPolicy       `toml:"cors,omitempty"`
		ContentTypes map[string]string `toml:"content_types,omitempty"`
		RedirectsCSV string            `toml:"redirects_csv,omitempty"`
		Redirects   map[string]string `toml:"redirects,omitempty"`
		Http        *Service           `toml:"http,omitempty"`
		Https       *Service           `toml:"https,omitempty"`
		// For reverse proxy, we'll use a map that TOML can handle
		ReverseProxy map[string]string `toml:"reverse_proxy,omitempty"`
		// The settings of wsfn/DR-0011; a field not named here is dropped.
		RemoteUserHeader string                       `toml:"remote_user_header,omitempty"`
		ResponseHeaders  map[string]map[string]string `toml:"response_headers,omitempty"`
		CORSRoutes       map[string]*CORSPolicy       `toml:"cors_routes,omitempty"`
		NoStatic         bool                         `toml:"no_static,omitempty"`
		// wsfn/DR-0017
		RedirectStatus map[string]int `toml:"redirect_status,omitempty"`
	}
	
	// Convert the WebService to the TOML-compatible version
	tomlWS := tomlCompatibleWebService{
		DocRoot:      ws.DocRoot,
		AccessFile:   ws.AccessFile,
		Access:       ws.Access,
		CORS:         ws.CORS,
		ContentTypes: ws.ContentTypes,
		RedirectsCSV: ws.RedirectsCSV,
		Redirects:   ws.Redirects,
		Http:        ws.Http,
		Https:       ws.Https,

		RemoteUserHeader: ws.RemoteUserHeader,
		ResponseHeaders:  ws.ResponseHeaders,
		CORSRoutes:       ws.CORSRoutes,
		NoStatic:         ws.NoStatic,
		RedirectStatus:   ws.RedirectStatus,
	}

	// Convert ReverseProxyService to map[string]string if it exists
	if ws.ReverseProxy != nil && ws.ReverseProxy.HasReverseProxyRoutes() {
		tomlWS.ReverseProxy = make(map[string]string)
		for prefix, target := range ws.ReverseProxy.routes {
			tomlWS.ReverseProxy[prefix] = target.TargetURL.String()
		}
	}
	
	buf := new(bytes.Buffer)
	tomlEncoder := toml.NewEncoder(buf)
	if err := tomlEncoder.Encode(tomlWS); err != nil {
		return err
	}
	return classifyWrite(os.WriteFile(fName, buf.Bytes(), 0600))
}

// dumpWebServiceJSON writes a JSON file.
func (ws *WebService) dumpWebServiceJSON(fName string) error {
	// Create a temporary struct that can be properly marshaled by JSON
	type jsonCompatibleWebService struct {
		DocRoot      string            `json:"htdocs"`
		AccessFile   string            `json:"access_file,omitempty"`
		Access       *Access           `json:"access,omitempty"`
		CORS         *CORSPolicy       `json:"cors,omitempty"`
		ContentTypes map[string]string `json:"content_types,omitempty"`
		RedirectsCSV string            `json:"redirects_csv,omitempty"`
		Redirects   map[string]string `json:"redirects,omitempty"`
		Http        *Service           `json:"http,omitempty"`
		Https       *Service           `json:"https,omitempty"`
		// For reverse proxy, we'll use a map that JSON can handle
		ReverseProxy map[string]string `json:"reverse_proxy,omitempty"`
		// The settings of wsfn/DR-0011; a field not named here is dropped.
		RemoteUserHeader string                       `json:"remote_user_header,omitempty"`
		ResponseHeaders  map[string]map[string]string `json:"response_headers,omitempty"`
		CORSRoutes       map[string]*CORSPolicy       `json:"cors_routes,omitempty"`
		NoStatic         bool                         `json:"no_static,omitempty"`
		// wsfn/DR-0017
		RedirectStatus map[string]int `json:"redirect_status,omitempty"`
	}
	
	// Convert the WebService to the JSON-compatible version
	jsonWS := jsonCompatibleWebService{
		DocRoot:      ws.DocRoot,
		AccessFile:   ws.AccessFile,
		Access:       ws.Access,
		CORS:         ws.CORS,
		ContentTypes: ws.ContentTypes,
		RedirectsCSV: ws.RedirectsCSV,
		Redirects:   ws.Redirects,
		Http:        ws.Http,
		Https:       ws.Https,

		RemoteUserHeader: ws.RemoteUserHeader,
		ResponseHeaders:  ws.ResponseHeaders,
		CORSRoutes:       ws.CORSRoutes,
		NoStatic:         ws.NoStatic,
		RedirectStatus:   ws.RedirectStatus,
	}

	// Convert ReverseProxyService to map[string]string if it exists
	if ws.ReverseProxy != nil && ws.ReverseProxy.HasReverseProxyRoutes() {
		jsonWS.ReverseProxy = make(map[string]string)
		for prefix, target := range ws.ReverseProxy.routes {
			jsonWS.ReverseProxy[prefix] = target.TargetURL.String()
		}
	}
	
	src, err := json.MarshalIndent(jsonWS, "", "    ")
	if err != nil {
		return err
	}
	return classifyWrite(os.WriteFile(fName, src, 0600))
}

// Run() starts a web service(s) described in the *WebService struct.
func (w *WebService) Run() error {
	var err error
	switch {
	case w.NoStatic:
		// No file is served, so there is no document root to default to the
		// working directory and publish (wsfn/DR-0011).
		log.Printf("Static files are off (no_static)")
	case w.DocRoot == "":
		w.DocRoot, err = os.Getwd()
		if err != nil {
			return err
		}
		fallthrough
	default:
		log.Printf("Document root %s", w.DocRoot)
	}
	// A policy that cannot work is refused before listening.
	if err = w.CORS.Validate(); err != nil {
		return err
	}
	if err = w.Access.Validate(); err != nil {
		return err
	}
	w.Access.logProtection()
	// A path in both redirects_csv and [redirects] is warned about here, once,
	// and not where the configuration is only being checked (wsfn/DR-0017).
	redirects, collisions, err := w.buildRedirects()
	if err != nil {
		return err
	}
	for _, c := range collisions {
		log.Print(c)
	}
	if err = validateContentTypes(w.ContentTypes); err != nil {
		return err
	}
	if err = validateCORSRoutes(w.CORSRoutes); err != nil {
		return err
	}
	if err = validateMounts(w.Mounts); err != nil {
		return err
	}
	if err = validateResponseHeaders(w.ResponseHeaders); err != nil {
		return err
	}
	if err = validateRemoteUserHeader(w.RemoteUserHeader); err != nil {
		return err
	}
	for _, s := range []*Service{w.Http, w.Https} {
		if err = s.Validate(); err != nil {
			return err
		}
	}
	if err = validateRedirectToHTTPS(w.Http, w.Https); err != nil {
		return err
	}
	if w.Http != nil {
		log.Printf("Listening for %s", w.Http.String())
		if w.Http.RedirectToHTTPS {
			log.Printf("The http service redirects to %s", w.Https.String())
		}
	}
	if w.Https != nil {
		log.Printf("Listening for %s", w.Https.String())
	}

	// Setup our Safe file system handler, unless no files are served.
	var fs SafeFileSystem
	if !w.NoStatic {
		fs, err = w.SafeFileSystem()
		if err != nil {
			return err
		}
	}
	// Refuse a bad certificate pair before listening, so a missing file is
	// 66 and a wrong one is 78 instead of an unclassified TLS error.
	if w.Https != nil {
		if w.Https.CertPEM == "" || w.Https.KeyPEM == "" {
			return ConfigError(fmt.Errorf("https needs both cert_pem and key_pem"))
		}
		if _, err := tls.LoadX509KeyPair(w.Https.CertPEM, w.Https.KeyPEM); err != nil {
			return classifyLoad(fmt.Errorf("%s, %s: %w", w.Https.CertPEM, w.Https.KeyPEM, err))
		}
	}

	//FIXME: Figure out a better way to stack up handlers...
	var handler http.Handler
	if w.NoStatic {
		// Nothing is served from disk: what is not proxied, redirected or
		// mounted is not found.
		handler = http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
			sendError(res, req, http.StatusNotFound, "Not Found")
		})
	} else {
		mux := http.NewServeMux()
		mux.Handle("/", ContentTypeRouter(w.ContentTypes, StaticMethodRouter(http.FileServer(fs))))

		// Build the middleware chain
		// Order: RequestLogger -> AccessHandler -> ReverseProxyRouter -> StaticRouter -> mux
		handler = MarkdownWebRouter(fs, mux)

		// Add StaticRouter for dot file protection and content type headers
		handler = StaticRouter(handler)
	}

	// Add ReverseProxyRouter if reverse proxy routes are configured
	if w.ReverseProxy != nil && w.ReverseProxy.HasReverseProxyRoutes() {
		handler = w.ReverseProxy.ReverseProxyRouter(handler)
	}
	
	// Mounted handlers of an embedding program win over a proxy route and a
	// file of the same path, and sit behind authentication like the rest
	// (wsfn/DR-0011).
	handler = MountRouter(w.Mounts, handler)

	// Add the redirects, behind authentication (a protected path stays
	// protected) and in front of the proxy and the files.
	if redirects.HasRedirectRoutes() {
		handler = redirects.RedirectRouter(handler)
	}

	// The remote user header is set after the login is checked and before the
	// proxy sees the request (wsfn/DR-0011).
	handler = RemoteUserRouter(w.RemoteUserHeader, w.Access, handler)

	// Add AccessHandler for authentication
	handler = AccessHandler(handler, w.Access)

	// Add the CORS policy in front of authentication: a preflight carries no
	// credentials, so it is answered before a login is asked for, and a 401
	// carries the headers or the browser cannot read it. The default is any
	// origin may read, as the documentation says.
	policy := w.CORS
	if policy == nil {
		policy = DefaultCORSPolicy()
	}
	handler = CORSRouter(policy, w.CORSRoutes, w.Mounts, handler)

	// Response headers by path prefix go on every response, an error or a
	// preflight included (wsfn/DR-0011).
	handler = ResponseHeaderRouter(w.ResponseHeaders, handler)

	// The http service sends everything to the https one when it is asked to,
	// outside all of the above (no login is asked for over http) and inside the
	// request log. The ACME challenge files go on through the rest.
	chain := handler

	// Add RequestLogger for request logging
	handler = RequestLogger(chain)
	httpHandler := handler
	if w.Http != nil && w.Http.RedirectToHTTPS {
		httpHandler = RequestLogger(HTTPSRedirectRouter(w.Https, chain))
	}

	// Run the configured services. The servers are kept so Shutdown can stop
	// them gracefully.
	var httpServer, httpsServer *http.Server
	switch {
	case w.Http != nil && w.Https != nil:
		httpServer = &http.Server{Addr: w.Http.Hostname(), Handler: httpHandler}
		if httpsServer, err = newTLSServer(w.Https, handler); err != nil {
			return err
		}
		if !w.running.add(httpServer, httpsServer) {
			return nil
		}
		// Run our http service in a go routine; as before, only the primary
		// https service's error is returned.
		go httpServer.ListenAndServe()
		return serveResult(httpsServer.ListenAndServeTLS("", ""))
	case w.Https != nil:
		if httpsServer, err = newTLSServer(w.Https, handler); err != nil {
			return err
		}
		if !w.running.add(httpsServer) {
			return nil
		}
		return serveResult(httpsServer.ListenAndServeTLS("", ""))
	case w.Http != nil:
		httpServer = &http.Server{Addr: w.Http.Hostname(), Handler: handler}
	default:
		httpServer = &http.Server{Addr: ":8000", Handler: handler}
	}
	if !w.running.add(httpServer) {
		return nil
	}
	return serveResult(httpServer.ListenAndServe())
}
