package wsfn

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
)

// staticMethods are the methods a static file service answers.
const staticMethods = "GET, HEAD, OPTIONS"

// statusOutcomes name the outcome of each status the way workspace DR-0020
// does, so a client can match outcomes and not bare numbers.
var statusOutcomes = map[int]string{
	http.StatusBadRequest:            "invalid",
	http.StatusUnauthorized:          "unauthenticated",
	http.StatusForbidden:             "forbidden",
	http.StatusNotFound:              "not_found",
	http.StatusMethodNotAllowed:      "invalid",
	http.StatusNotAcceptable:         "invalid",
	http.StatusConflict:              "conflict",
	http.StatusRequestEntityTooLarge: "too_large",
	http.StatusUnsupportedMediaType:  "invalid",
	http.StatusUnprocessableEntity:   "invalid",
	http.StatusTooManyRequests:       "unavailable",
	http.StatusInternalServerError:   "internal",
	http.StatusBadGateway:            "unavailable",
	http.StatusServiceUnavailable:    "unavailable",
	http.StatusGatewayTimeout:        "unavailable",
}

// statusOutcome returns the DR-0020 outcome name for an HTTP status: for
// example "forbidden" for 403. A status DR-0020 gives no outcome is "unexpected".
//
// @param status {int} an HTTP status code
// @returns {string} the outcome name
// @example
//
//	fmt.Println(statusOutcome(404)) // not_found
func statusOutcome(status int) string {
	if outcome, ok := statusOutcomes[status]; ok {
		return outcome
	}
	return "unexpected"
}

// acceptsJSON returns true if an Accept header value asks for JSON and does
// not also ask for HTML, which is what a person's browser sends. A client
// that asks for neither gets a plain page.
func acceptsJSON(accept string) bool {
	wantsJSON, wantsHTML := false, false
	for _, part := range strings.Split(accept, ",") {
		fields := strings.Split(part, ";")
		mediaType := strings.ToLower(strings.TrimSpace(fields[0]))
		if mediaType != "application/json" && mediaType != "text/html" {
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
		if refused {
			continue
		}
		if mediaType == "application/json" {
			wantsJSON = true
		} else {
			wantsHTML = true
		}
	}
	return wantsJSON && !wantsHTML
}

// sendError writes an error response the service makes itself. A person's
// browser gets a plain page with the status. A client that asks for JSON gets
// {"error": {"status": N, "outcome": "...", "message": "..."}} (workspace
// DR-0020). The message is short and never carries a stack trace, a secret or
// another user's data; put the detail in the log.
//
// @param w {http.ResponseWriter} the response
// @param r {*http.Request} the request, read for its Accept header
// @param status {int} the HTTP status to send
// @param message {string} a short message for the reader
// @example
//
//	sendError(w, r, http.StatusForbidden, "Forbidden")
func sendError(w http.ResponseWriter, r *http.Request, status int, message string) {
	if !acceptsJSON(r.Header.Get("Accept")) {
		http.Error(w, message, status)
		return
	}
	type errorObject struct {
		Status  int    `json:"status"`
		Outcome string `json:"outcome"`
		Message string `json:"message"`
	}
	src, err := json.Marshal(map[string]errorObject{"error": {Status: status, Outcome: statusOutcome(status), Message: message}})
	if err != nil {
		http.Error(w, message, status)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	w.Write(append(src, '\n'))
}

// printableASCII returns true if s has only printable ASCII characters
// (0x20 to 0x7e). An HTTP header value is bytes, not UTF-8: a browser reads
// every byte above 0x7f as ISO-8859-1, so a UTF-8 rune in a header arrives
// mangled (and some runtimes refuse it outright; COLD hit this in its
// Location headers, cold#85).
func printableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// basicChallenge returns the WWW-Authenticate value for a Basic realm. It is
// always one valid ASCII header: a quote or backslash in the realm is escaped,
// and any character that cannot go in a header (non-ASCII, a control
// character, a line break) is replaced with "?" so nothing reaches the browser
// mangled and no header can be injected. Validate refuses such a realm in a
// configuration; this is the second line of defence.
//
// @param realm {string} the realm from the configuration
// @returns {string} the header value, e.g. Basic realm="Restricted Area"
// @example
//
//	w.Header().Set("WWW-Authenticate", basicChallenge("Restricted Area"))
func basicChallenge(realm string) string {
	var sb strings.Builder
	for _, r := range realm {
		switch {
		case r == '"' || r == '\\':
			sb.WriteByte('\\')
			sb.WriteRune(r)
		case r < 0x20 || r > 0x7e:
			sb.WriteByte('?')
		default:
			sb.WriteRune(r)
		}
	}
	return `Basic realm="` + sb.String() + `"`
}

// StaticMethodRouter wraps a handler that serves static files so only the
// methods a static service answers get through: GET and HEAD. Anything else is
// answered 405 with an Allow header, not a file. OPTIONS is answered by
// StaticRouter.
//
// @param next {http.Handler} the static file handler, e.g. http.FileServer
// @returns {http.Handler} a handler that answers 405 for any other method
// @example
//
//	mux.Handle("/", wsfn.StaticMethodRouter(http.FileServer(fs)))
func StaticMethodRouter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", staticMethods)
			sendError(w, r, http.StatusMethodNotAllowed, "Method Not Allowed")
			ResponseLogger(r, http.StatusMethodNotAllowed, nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// proxyError is the reverse proxy's error handler. net/http answers 502 for
// every failure to reach a backend; DR-0020 tells them apart: a backend that
// timed out is 504, one that cannot be reached is 503, and one that answered
// with something that is not HTTP is 502. A client that has gone away is
// logged and not answered.
//
// @param w {http.ResponseWriter} the response
// @param r {*http.Request} the request that was being proxied
// @param err {error} what the proxy failed with
// @example
//
//	proxy.ErrorHandler = proxyError
func proxyError(w http.ResponseWriter, r *http.Request, err error) {
	var (
		status  = http.StatusBadGateway
		message = "Bad Gateway"
		netErr  net.Error
		opErr   *net.OpError
	)
	switch {
	case errors.Is(err, context.Canceled):
		log.Printf("reverse proxy %s %s, client went away: %s", r.Method, r.URL.Path, err)
		return
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		status, message = http.StatusGatewayTimeout, "Gateway Timeout"
	case errors.As(err, &opErr) && opErr.Op == "dial":
		status, message = http.StatusServiceUnavailable, "Service Unavailable"
	}
	log.Printf("reverse proxy %s %s, %d: %s", r.Method, r.URL.Path, status, err)
	sendError(w, r, status, message)
}
