package wsfn

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

// This file holds redirect_to_https, the setting of the http service that
// sends every request to the https service (wsfn/DR-0016).

// validateRedirectToHTTPS checks redirect_to_https is set where it works: on
// the http service, with an https service to go to. A redirect to a service
// that is not there would be a site that answers nothing. A bad setting is a
// configuration error, exit 78.
func validateRedirectToHTTPS(httpService, httpsService *Service) error {
	if httpsService != nil && httpsService.RedirectToHTTPS {
		return ConfigError(fmt.Errorf("https: redirect_to_https belongs in [http]: it makes the http service redirect to the https one"))
	}
	if httpService != nil && httpService.RedirectToHTTPS && httpsService == nil {
		return ConfigError(fmt.Errorf("http: redirect_to_https needs an https service to redirect to; add [https], or remove the setting"))
	}
	return nil
}

// isACMEChallengePath reports whether p is a token file of an ACME HTTP-01
// challenge, which certbot --webroot fetches over http and which the redirect
// must not take away: only a token directly in /.well-known/acme-challenge/ at
// the top of the site, as the static service serves it (IsWellKnownFile).
func isACMEChallengePath(p string) bool {
	return strings.HasPrefix(p, "/.well-known/acme-challenge/") && IsWellKnownFile(p)
}

// HTTPSRedirectRouter answers every request with a 308 to the https service,
// the path and query as they were sent: 308, not 301, so a POST stays a POST.
// The one exception is the token file of an ACME challenge, which goes on to
// next. It is put outside everything else, so no login is asked for over http.
//
// The address to send the browser to is the https service's host and port, not
// the Host header, which the client chooses. The exception is a host that is no
// address (0.0.0.0 or ::, an https service on every interface): then the host
// of the request is used, with the https port, if it is a plain host name or
// address, and the request is a 400 if it is not. A port of 443 is left out. A
// nil https service passes everything through unchanged.
//
// @param https {*Service} the https service to send requests to
// @param next {http.Handler} the handler for the ACME challenge files
// @returns {http.Handler} the handler to give the http service
// @example
//
//	h := HTTPSRedirectRouter(&Service{Scheme: "https", Host: "example.org", Port: "443"}, mux)
//	// GET http://example.org/a?b=1 gets 308, Location: https://example.org/a?b=1
func HTTPSRedirectRouter(https *Service, next http.Handler) http.Handler {
	if https == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isACMEChallengePath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		target, ok := https.redirectTarget(r.Host)
		if !ok {
			sendError(w, r, http.StatusBadRequest, "Bad Request")
			return
		}
		http.Redirect(w, r, "https://"+target+r.URL.RequestURI(), http.StatusPermanentRedirect)
	})
}

// redirectTarget returns the host and port, in the form of a URL's authority,
// that a request for the Host header value host is sent to, and false when the
// request has to be refused.
func (s *Service) redirectTarget(host string) (string, bool) {
	h, port, err := net.SplitHostPort(s.Hostname())
	if err != nil {
		return "", false
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsUnspecified() {
		if h, ok := hostOfRequest(host); ok {
			return authority(h, port), true
		}
		return "", false
	}
	return authority(h, port), true
}

// authority writes a host and port as a URL does: an IPv6 address in brackets,
// and no port when it is 443.
func authority(host, port string) string {
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port == "443" {
		return host
	}
	return host + ":" + port
}

// hostOfRequest returns the host of a Host header value, without its port, if
// it is a plain host name or an IP address and nothing else: a Host header goes
// into a Location header, and "evil.com/x", "user@evil.com" and the like must
// not.
func hostOfRequest(hostHeader string) (string, bool) {
	var host, port string
	switch {
	case hostHeader == "":
		return "", false
	case hostHeader[0] == '[':
		end := strings.Index(hostHeader, "]")
		if end < 0 {
			return "", false
		}
		host, port = hostHeader[1:end], hostHeader[end+1:]
		if port != "" && port[0] != ':' {
			return "", false
		}
		port = strings.TrimPrefix(port, ":")
		if ip := net.ParseIP(host); ip == nil || !strings.Contains(host, ":") {
			return "", false
		}
	default:
		host = hostHeader
		if i := strings.Index(hostHeader, ":"); i >= 0 {
			host, port = hostHeader[:i], hostHeader[i+1:]
		}
		if !isHostName(host) {
			return "", false
		}
	}
	for _, c := range port {
		if c < '0' || c > '9' {
			return "", false
		}
	}
	return strings.ToLower(host), true
}

// isHostName reports whether s is an IPv4 address or a host name: dot separated
// labels of letters, digits and hyphens, none empty, none starting or ending
// with a hyphen, none longer than 63 characters.
func isHostName(s string) bool {
	if ip := net.ParseIP(s); ip != nil {
		return !strings.Contains(s, ":")
	}
	if s == "" || len(s) > 253 {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}
