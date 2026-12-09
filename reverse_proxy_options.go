//
// reverse_proxy_options.go - per route reverse proxy options, wsfn/DR-0021
// (issues #6 and #7). A route in [reverse_proxy] is a URL string, or a table:
//
//	[reverse_proxy."/search"]
//	url          = "http://127.0.0.1:8900"
//	host         = "backend"   # "client" (default) | "backend"
//	strip_prefix = false       # default true
//	match        = "exact"     # "prefix" (default) | "exact"
//	suffixes     = [".html"]   # only with match = "exact"
//
// Copyright (c) 2026, Caltech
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
	"fmt"
	"net/http/httputil"
	"net/url"
	"sort"
	"strings"
)

// The values of the host and match options.
const (
	HostClient  = "client"
	HostBackend = "backend"
	MatchPrefix = "prefix"
	MatchExact  = "exact"
)

// ReverseProxyOptions are the settings of one reverse proxy route. The zero
// value of every field but URL is the default, so the string form of a route
// is ReverseProxyOptions{URL: s}.
type ReverseProxyOptions struct {
	// URL is the backend's base URL (required).
	URL string
	// Host is HostClient (default: the client's Host header is passed on,
	// as Apache's ProxyPreserveHost On and nginx's $host do) or HostBackend
	// (the backend's own host and port, which is the nginx and Apache
	// default).
	Host string
	// KeepPrefix sends the matched prefix to the backend; the default
	// strips it.
	KeepPrefix bool
	// Match is MatchPrefix (default) or MatchExact.
	Match string
	// Suffixes, with MatchExact, are extensions that also match, e.g.
	// ".html" makes "/search" match "/search.html" too.
	Suffixes []string
}

// routeKeys are the keys a route table may hold.
var routeKeys = map[string]bool{
	"url": true, "host": true, "strip_prefix": true, "match": true, "suffixes": true,
}

// isPlain reports whether every option but URL has its default, so the route
// is written as a string.
func (o ReverseProxyOptions) isPlain() bool {
	return (o.Host == "" || o.Host == HostClient) && !o.KeepPrefix &&
		(o.Match == "" || o.Match == MatchPrefix) && len(o.Suffixes) == 0
}

// value is the route as it is written to a config file: a string when plain,
// a table of the non-default options otherwise.
func (o ReverseProxyOptions) value() interface{} {
	if o.isPlain() {
		return o.URL
	}
	m := map[string]interface{}{"url": o.URL}
	if o.Host == HostBackend {
		m["host"] = HostBackend
	}
	if o.KeepPrefix {
		m["strip_prefix"] = false
	}
	if o.Match == MatchExact {
		m["match"] = MatchExact
	}
	if len(o.Suffixes) > 0 {
		m["suffixes"] = append([]string(nil), o.Suffixes...)
	}
	return m
}

// routeValues is every route as it is written to a config file.
func (rps *ReverseProxyService) routeValues() map[string]interface{} {
	result := make(map[string]interface{}, len(rps.routes))
	for prefix, target := range rps.routes {
		o := target.Options
		o.URL = target.TargetURL.String()
		result[prefix] = o.value()
	}
	return result
}

// parseRouteValue reads one route from a decoded TOML or JSON value, a string
// or a table. A key it does not read is an error (wsfn/DR-0014).
func parseRouteValue(v interface{}) (ReverseProxyOptions, error) {
	switch x := v.(type) {
	case string:
		return ReverseProxyOptions{URL: x}, nil
	case map[string]interface{}:
		var o ReverseProxyOptions
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if !routeKeys[k] {
				return o, fmt.Errorf("unknown key %q (known: host, match, strip_prefix, suffixes, url)", k)
			}
		}
		var ok bool
		if raw, has := x["url"]; has {
			if o.URL, ok = raw.(string); !ok {
				return o, fmt.Errorf("url must be a string")
			}
		}
		if raw, has := x["host"]; has {
			if o.Host, ok = raw.(string); !ok {
				return o, fmt.Errorf("host must be a string")
			}
		}
		if raw, has := x["match"]; has {
			if o.Match, ok = raw.(string); !ok {
				return o, fmt.Errorf("match must be a string")
			}
		}
		if raw, has := x["strip_prefix"]; has {
			strip, isBool := raw.(bool)
			if !isBool {
				return o, fmt.Errorf("strip_prefix must be true or false")
			}
			o.KeepPrefix = !strip
		}
		if raw, has := x["suffixes"]; has {
			list, isList := raw.([]interface{})
			if !isList {
				return o, fmt.Errorf("suffixes must be a list of strings")
			}
			for _, item := range list {
				s, isString := item.(string)
				if !isString {
					return o, fmt.Errorf("suffixes must be a list of strings")
				}
				o.Suffixes = append(o.Suffixes, s)
			}
		}
		return o, nil
	}
	return ReverseProxyOptions{}, fmt.Errorf("a route is a URL string or a table, not %T", v)
}

// addRoutes adds every route of a decoded reverse_proxy table, in key order
// so an error is the same each run.
func (rps *ReverseProxyService) addRoutes(m map[string]interface{}) error {
	prefixes := make([]string, 0, len(m))
	for prefix := range m {
		prefixes = append(prefixes, prefix)
	}
	sort.Strings(prefixes)
	for _, prefix := range prefixes {
		o, err := parseRouteValue(m[prefix])
		if err != nil {
			return fmt.Errorf("reverse proxy route %q: %w", prefix, err)
		}
		if err := rps.AddReverseProxyRouteOptions(prefix, o); err != nil {
			return fmt.Errorf("reverse proxy route %q: %w", prefix, err)
		}
	}
	return nil
}

// validate checks the options and fills the defaults.
func (o *ReverseProxyOptions) validate() error {
	switch o.Host {
	case "":
		o.Host = HostClient
	case HostClient, HostBackend:
	default:
		return fmt.Errorf("host must be %q or %q, not %q", HostClient, HostBackend, o.Host)
	}
	switch o.Match {
	case "":
		o.Match = MatchPrefix
	case MatchPrefix, MatchExact:
	default:
		return fmt.Errorf("match must be %q or %q, not %q", MatchPrefix, MatchExact, o.Match)
	}
	if len(o.Suffixes) > 0 && o.Match != MatchExact {
		return fmt.Errorf("suffixes need match = %q", MatchExact)
	}
	if len(o.Suffixes) > 0 && !o.KeepPrefix {
		// Stripping the path would leave the suffix alone, e.g. ".html".
		return fmt.Errorf("suffixes need strip_prefix = false")
	}
	seen := map[string]bool{}
	for _, s := range o.Suffixes {
		if len(s) < 2 || !strings.HasPrefix(s, ".") {
			return fmt.Errorf("suffix %q must start with a dot and name an extension", s)
		}
		if seen[s] {
			return fmt.Errorf("suffix %q is listed twice", s)
		}
		seen[s] = true
	}
	return nil
}

// exactPaths is the set of paths an exact route answers: its path, and the
// path with each suffix.
func exactPaths(path string, suffixes []string) []string {
	paths := []string{path}
	for _, s := range suffixes {
		paths = append(paths, path+s)
	}
	return paths
}

// AddReverseProxyRouteOptions adds a route with its options, after checking
// them and that the route does not collide with another.
func (rps *ReverseProxyService) AddReverseProxyRouteOptions(prefix string, o ReverseProxyOptions) error {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return fmt.Errorf("empty prefix not allowed")
	}
	if strings.TrimSpace(o.URL) == "" {
		return fmt.Errorf("empty target URL not allowed")
	}
	parsedURL, err := url.Parse(o.URL)
	if err != nil {
		return fmt.Errorf("invalid URL %q: %w", o.URL, err)
	}
	// Only http and https are supported.
	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return fmt.Errorf("unsupported scheme %q, only http and https are supported", parsedURL.Scheme)
	}
	if err := o.validate(); err != nil {
		return err
	}
	if rps.routes == nil {
		rps.routes = make(map[string]*ReverseProxyTarget)
	}

	// Collisions. Prefix routes may not overlap each other. Exact routes may
	// not answer a path another exact route answers, and an exact route may
	// not share its path with a prefix route. An exact route and a prefix
	// route that only contains it (exact /search, prefix /) coexist, and the
	// exact one wins.
	normalized := prefix
	if !strings.HasSuffix(normalized, "/") {
		normalized += "/"
	}
	mine := map[string]bool{}
	if o.Match == MatchExact {
		for _, p := range exactPaths(prefix, o.Suffixes) {
			mine[p] = true
		}
	}
	for existing, t := range rps.routes {
		existingNormalized := existing
		if !strings.HasSuffix(existingNormalized, "/") {
			existingNormalized += "/"
		}
		switch {
		case o.Match == MatchExact && t.Options.Match == MatchExact:
			for _, p := range exactPaths(existing, t.Options.Suffixes) {
				if mine[p] {
					return fmt.Errorf("route %q collides with existing route %q on %q", prefix, existing, p)
				}
			}
		case o.Match == MatchExact:
			if existingNormalized == prefix+"/" {
				return fmt.Errorf("route %q collides with existing route %q", prefix, existing)
			}
		case t.Options.Match == MatchExact:
			if normalized == existing+"/" {
				return fmt.Errorf("route %q collides with existing route %q", prefix, existing)
			}
		default:
			if strings.HasPrefix(normalized, existingNormalized) || strings.HasPrefix(existingNormalized, normalized) {
				return fmt.Errorf("route %q collides with existing route %q", prefix, existing)
			}
		}
	}

	proxy := newRouteProxy(parsedURL, o)
	proxy.ErrorHandler = proxyError
	// Stored under the prefix as written, as before; step 2 of the plan
	// normalises how a prefix route matches.
	rps.routes[prefix] = &ReverseProxyTarget{TargetURL: parsedURL, Proxy: proxy, Options: o}
	return nil
}

// newRouteProxy builds the proxy of a route.
//
// With host = "client" (the default) it is the standard single host proxy,
// which leaves the request's Host alone and forwards headers as it always
// has, so an existing site does not change. With host = "backend" it uses
// Rewrite: the backend sees its own host and port, and the proxy sets
// X-Forwarded-For, -Host and -Proto itself (SetXForwarded), discarding any
// copy the client sent, so the client's original Host reaches the backend
// only in X-Forwarded-Host and cannot be spoofed. Apache appends to an
// incoming X-Forwarded-Host instead; nginx sends none unless told to.
func newRouteProxy(target *url.URL, o ReverseProxyOptions) *httputil.ReverseProxy {
	if o.Host != HostBackend {
		return httputil.NewSingleHostReverseProxy(target)
	}
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			// SetURL points the outbound request at the backend and
			// clears Out.Host, so the backend's host is sent.
			pr.SetURL(target)
			pr.SetXForwarded()
		},
	}
}

// matchRoute finds the route that answers a request path. An exact route
// (its path, or its path with a listed suffix) wins over a prefix route. A
// prefix route matches on its prefix with a trailing slash, so "/search"
// matches "/search/x" but not "/searchfoo" and not "/search" itself (use an
// exact route for that, wsfn/DR-0021); the longest prefix wins.
//
// strip is the part of the path to remove before forwarding, empty when the
// route keeps its prefix.
func (rps *ReverseProxyService) matchRoute(reqPath string) (target *ReverseProxyTarget, strip string) {
	if rps == nil {
		return nil, ""
	}
	for key, t := range rps.routes {
		if t.Options.Match != MatchExact {
			continue
		}
		for _, p := range exactPaths(key, t.Options.Suffixes) {
			if reqPath == p {
				if t.Options.KeepPrefix {
					return t, ""
				}
				return t, key
			}
		}
	}
	longest := ""
	for key, t := range rps.routes {
		if t.Options.Match == MatchExact {
			continue
		}
		normalized := key
		if !strings.HasSuffix(normalized, "/") {
			normalized += "/"
		}
		if strings.HasPrefix(reqPath, normalized) && len(normalized) > len(longest) {
			longest = normalized
			target = t
		}
	}
	if target == nil {
		return nil, ""
	}
	if target.Options.KeepPrefix {
		return target, ""
	}
	return target, longest
}
