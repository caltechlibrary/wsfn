// handler.go - the webtzconv HTTP handler: conversions, the index page, the
// Host check, error and content negotiation.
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
package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/caltechlibrary/wsfn"
)

// The representations webtzconv can send, in the order it prefers them when a
// client has no preference (an empty Accept, or */*).
const (
	mimeMarkdown = "text/markdown"
	mimeHTML     = "text/html"
	mimeJSON     = "application/json"
)

var offerOrder = []string{mimeMarkdown, mimeHTML, mimeJSON}

var contentTypes = map[string]string{
	mimeMarkdown: "text/markdown; charset=utf-8",
	mimeHTML:     "text/html; charset=utf-8",
	mimeJSON:     "application/json",
}

// suffixTypes are the path suffixes of /convert that choose a representation
// whatever the Accept header says.
var suffixTypes = map[string]string{".json": mimeJSON, ".html": mimeHTML, ".md": mimeMarkdown}

// service answers requests for one listening address.
type service struct {
	hosts map[string]bool // the Host header values that are answered
}

// newHandler returns the service. self is the host:port it listens on: only
// that Host is answered, and on loopback also localhost, 127.0.0.1 and [::1]
// with the same port. Any other Host is 421 Misdirected Request. This is the
// check a reverse proxy has to satisfy with host = "backend".
func newHandler(self string) http.Handler {
	s := &service{hosts: allowedHosts(self)}
	return http.HandlerFunc(s.serve)
}

func allowedHosts(self string) map[string]bool {
	self = strings.ToLower(self)
	hosts := map[string]bool{self: true}
	host, port, err := net.SplitHostPort(self)
	if err != nil {
		return hosts
	}
	if ip := net.ParseIP(host); host == "localhost" || (ip != nil && ip.IsLoopback()) {
		for _, name := range []string{"localhost", "127.0.0.1", "[::1]"} {
			hosts[name+":"+port] = true
		}
	}
	if port == "80" { // a client leaves the default port out of Host
		hosts[strings.Trim(host, "[]")] = true
		hosts[host] = true
		if strings.Contains(host, ":") {
			hosts["["+host+"]"] = true
		}
	}
	return hosts
}

// routeFor names what a path asks for. forced is the representation a suffix
// chooses, empty when the client's Accept header decides.
func routeFor(path string) (name, forced string, found bool) {
	switch path {
	case "/":
		return "index", "", true
	case "/convert":
		return "convert", "", true
	}
	if rest, ok := strings.CutPrefix(path, "/convert"); ok {
		if typ, ok := suffixTypes[rest]; ok {
			return "convert", typ, true
		}
	}
	return "", "", false
}

func (s *service) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Server", "webtzconv/"+wsfn.Version)
	name, forced, found := routeFor(r.URL.Path)
	if !s.hosts[strings.ToLower(r.Host)] {
		s.fail(w, r, forced, http.StatusMisdirectedRequest, fmt.Sprintf("this service does not answer the Host %q", r.Host))
		return
	}
	if !found {
		s.fail(w, r, "", http.StatusNotFound, fmt.Sprintf("there is no %q here; try /convert", r.URL.Path))
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		s.fail(w, r, forced, http.StatusMethodNotAllowed, fmt.Sprintf("%s is not allowed; use GET or HEAD", r.Method))
		return
	}
	typ := forced
	if typ == "" {
		var ok bool
		if typ, ok = negotiate(r.Header.Get("Accept"), offerOrder); !ok {
			s.fail(w, r, "", http.StatusNotAcceptable, "this service answers text/markdown, text/html and application/json")
			return
		}
	}
	switch name {
	case "index":
		s.send(w, r, typ, forced == "", http.StatusOK, renderIndex(typ, clientBase(r)))
	case "convert":
		res, bad := convert(r.URL.Query())
		if bad != nil {
			s.fail(w, r, forced, http.StatusBadRequest, bad.Error())
			return
		}
		addAlternateLinks(w, r)
		s.send(w, r, typ, forced == "", http.StatusOK, renderConversion(typ, res))
	}
}

// send writes an answer. negotiated says the Accept header chose it, which
// the Vary header must record.
func (s *service) send(w http.ResponseWriter, r *http.Request, typ string, negotiated bool, status int, body []byte) {
	h := w.Header()
	h.Set("Content-Type", contentTypes[typ])
	if negotiated {
		h.Set("Vary", "Accept")
	}
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		w.Write(body)
	}
}

// fail writes an error as the representation the client asked for (forced by
// a suffix, or negotiated), JSON when it asked for none we have.
func (s *service) fail(w http.ResponseWriter, r *http.Request, forced string, status int, message string) {
	typ, negotiated := forced, forced == ""
	if typ == "" {
		var ok bool
		if typ, ok = negotiate(r.Header.Get("Accept"), offerOrder); !ok {
			typ = mimeJSON
		}
	}
	s.send(w, r, typ, negotiated, status, renderError(typ, status, message))
}

// addAlternateLinks says where the other representations of this answer are,
// with relative references so they resolve under any prefix a front end uses.
func addAlternateLinks(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.RawQuery
	if strings.ContainsAny(raw, "<> \"\\") || strings.IndexFunc(raw, func(c rune) bool { return c < 0x20 || c > 0x7e }) >= 0 {
		return // not safe in a header; leave the links out
	}
	if raw != "" {
		raw = "?" + raw
	}
	for _, alt := range []struct{ suffix, typ string }{{".json", mimeJSON}, {".html", mimeHTML}, {".md", mimeMarkdown}} {
		w.Header().Add("Link", fmt.Sprintf("<convert%s%s>; rel=\"alternate\"; type=\"%s\"", alt.suffix, raw, alt.typ))
	}
}

// ---------------------------------------------------------------------
// the base URL a client used
// ---------------------------------------------------------------------

var hostPattern = regexp.MustCompile(`^([A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?|\[[0-9A-Fa-f:.]+\])(:[0-9]{1,5})?$`)

// firstValue is the first element of a header value that a chain of proxies
// made into a comma separated list.
func firstValue(v string) string {
	first, _, _ := strings.Cut(v, ",")
	return strings.TrimSpace(first)
}

// clientBase is the scheme and host the client used, for the links the index
// page shows. When the request came through a proxy that sets X-Forwarded-Proto
// and X-Forwarded-Host they win, but only when they are well formed (http or
// https, and a host name or address with an optional port); otherwise the
// Host header does. A service that trusts these headers must not be reachable
// except through the proxy: anyone who can reach it directly can set them.
func clientBase(r *http.Request) string {
	scheme := "http"
	if p := strings.ToLower(firstValue(r.Header.Get("X-Forwarded-Proto"))); p == "http" || p == "https" {
		scheme = p
	}
	host := r.Host
	if h := firstValue(r.Header.Get("X-Forwarded-Host")); hostPattern.MatchString(h) {
		host = h
	}
	return scheme + "://" + host
}

// ---------------------------------------------------------------------
// conversion
// ---------------------------------------------------------------------

type zoneView struct {
	Zone         string `json:"zone"`
	Time         string `json:"time"`
	Offset       string `json:"offset"`
	Abbreviation string `json:"abbreviation"`
}

type conversionResult struct {
	From zoneView   `json:"from"`
	To   []zoneView `json:"to"`
}

type requestError struct{ message string }

func (e *requestError) Error() string { return e.message }

func badRequest(format string, a ...any) *requestError {
	return &requestError{fmt.Sprintf(format, a...)}
}

var zoneNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_+/-]{0,63}$`)

// loadZone finds an IANA time zone by name. The name is checked before the
// time package looks for it, so a client cannot make the service open
// anything but a zone, and "Local" (the server's own zone) is refused.
func loadZone(name string) (*time.Location, *requestError) {
	if zoneNamePattern.MatchString(name) && name != "Local" {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc, nil
		}
	}
	return nil, badRequest("unknown time zone %q: use an IANA name such as America/Los_Angeles or Europe/London", name)
}

// view describes t in zone. Before standard time was adopted a zone's offset
// could have seconds (local mean time, +12:13:48 at Chatham) and RFC 3339 has
// no way to write them: the time printed would be up to a minute off the
// instant. That is refused rather than answered wrongly.
func view(zone string, t time.Time) (zoneView, *requestError) {
	abbr, off := t.Zone()
	if off%60 != 0 {
		return zoneView{}, badRequest("in %s the clocks were %+d seconds from UTC at that time (local mean time, before standard time), which is not a whole number of minutes: RFC 3339 cannot write it, so the service will not answer", zone, off)
	}
	return zoneView{Zone: zone, Time: t.Format(time.RFC3339), Offset: t.Format("-07:00"), Abbreviation: abbr}, nil
}

var localLayouts = []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"}

// resolveLocal turns a wall clock reading (the fields of wall, read as UTC)
// into the one instant it names in loc. A reading that does not exist
// (clocks skipped it) or that names two instants (clocks repeated it) is an
// error: guessing is how a conversion service gets the wrong answer.
func resolveLocal(wall time.Time, loc *time.Location, input string) (time.Time, *requestError) {
	offsets := map[int]bool{}
	for _, d := range []time.Duration{-24 * time.Hour, 24 * time.Hour} {
		_, off := wall.Add(d).In(loc).Zone()
		offsets[off] = true
	}
	const layout = "2006-01-02T15:04:05"
	var found []time.Time
	for off := range offsets {
		instant := wall.Add(-time.Duration(off) * time.Second)
		if instant.In(loc).Format(layout) != wall.Format(layout) {
			continue
		}
		dup := false
		for _, f := range found {
			dup = dup || f.Equal(instant)
		}
		if !dup {
			found = append(found, instant)
		}
	}
	switch len(found) {
	case 1:
		return found[0].In(loc), nil
	case 0:
		return time.Time{}, badRequest("the time %q does not exist in %s (the clocks skip it): give an RFC 3339 time with an offset instead", input, loc)
	}
	return time.Time{}, badRequest("the time %q happens twice in %s (the clocks repeat it): give an RFC 3339 time with an offset instead", input, loc)
}

// convert reads a conversion request: time, from, and one or more to.
func convert(q url.Values) (*conversionResult, *requestError) {
	var toNames []string
	for _, v := range q["to"] {
		for _, name := range strings.Split(v, ",") {
			if name = strings.TrimSpace(name); name != "" {
				toNames = append(toNames, name)
			}
		}
	}
	if len(toNames) == 0 {
		return nil, badRequest("to is required: give one or more zone names, for example to=Europe/London,Asia/Tokyo")
	}
	fromName := strings.TrimSpace(q.Get("from"))
	input := strings.TrimSpace(q.Get("time"))

	var (
		res  conversionResult
		when time.Time
	)
	switch {
	case input == "":
		name := fromName
		if name == "" {
			name = "UTC"
		}
		loc, bad := loadZone(name)
		if bad != nil {
			return nil, bad
		}
		when = now().In(loc)
		v, bad := view(name, when)
		if bad != nil {
			return nil, bad
		}
		res.From = v
	default:
		if t, err := time.Parse(time.RFC3339, input); err == nil {
			if fromName != "" {
				return nil, badRequest("the time %q has an offset, so from must not be given", input)
			}
			when = t
			v, bad := view("the given offset", t)
			if bad != nil {
				return nil, bad
			}
			res.From = v
			res.From.Zone = ""
			if strings.HasSuffix(strings.ToUpper(input), "Z") {
				res.From.Zone = "UTC"
			}
			break
		}
		name := fromName
		if name == "" {
			name = "UTC"
		}
		loc, bad := loadZone(name)
		if bad != nil {
			return nil, bad
		}
		var wall time.Time
		parsed := false
		for _, layout := range localLayouts {
			if t, err := time.Parse(layout, input); err == nil {
				wall, parsed = t, true
				break
			}
		}
		if !parsed {
			return nil, badRequest("cannot read the time %q: use RFC 3339 (2026-12-09T09:00:00-08:00 or 2026-12-09T17:00:00Z) or a local time with from (2026-12-09T09:00:00)", input)
		}
		t, bad := resolveLocal(wall, loc, input)
		if bad != nil {
			return nil, bad
		}
		when = t
		v, bad := view(name, t)
		if bad != nil {
			return nil, bad
		}
		res.From = v
	}
	for _, name := range toNames {
		loc, bad := loadZone(name)
		if bad != nil {
			return nil, bad
		}
		v, bad := view(name, when.In(loc))
		if bad != nil {
			return nil, bad
		}
		res.To = append(res.To, v)
	}
	return &res, nil
}

// ---------------------------------------------------------------------
// the representations
// ---------------------------------------------------------------------

// codeSpan is s as a Markdown code span, whatever backticks it holds, so what
// a client sent cannot become Markdown (or the raw HTML Markdown allows).
func codeSpan(s string) string {
	longest, run := 0, 0
	for _, c := range s {
		if c == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") {
		return fence + " " + s + " " + fence
	}
	return fence + s + fence
}

func zoneLabel(z string) string {
	if z == "" {
		return "(offset)"
	}
	return z
}

func renderConversion(typ string, res *conversionResult) []byte {
	switch typ {
	case mimeJSON:
		out, _ := json.Marshal(res)
		return append(out, '\n')
	case mimeHTML:
		var b strings.Builder
		b.WriteString("<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><title>Time conversion</title></head>\n<body>\n<h1>Time conversion</h1>\n")
		b.WriteString("<table>\n<thead><tr><th>Role</th><th>Zone</th><th>Time</th><th>Offset</th><th>Abbreviation</th></tr></thead>\n<tbody>\n")
		row := func(role string, z zoneView) {
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>\n", role,
				html.EscapeString(zoneLabel(z.Zone)), html.EscapeString(z.Time), html.EscapeString(z.Offset), html.EscapeString(z.Abbreviation))
		}
		row("from", res.From)
		for _, z := range res.To {
			row("to", z)
		}
		b.WriteString("</tbody>\n</table>\n</body></html>\n")
		return []byte(b.String())
	}
	var b strings.Builder
	b.WriteString("# Time conversion\n\n| Role | Zone | Time | Offset | Abbreviation |\n|---|---|---|---|---|\n")
	row := func(role string, z zoneView) {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", role, codeSpan(zoneLabel(z.Zone)), codeSpan(z.Time), codeSpan(z.Offset), codeSpan(z.Abbreviation))
	}
	row("from", res.From)
	for _, z := range res.To {
		row("to", z)
	}
	return []byte(b.String())
}

var indexEndpoints = []struct {
	Path     string   `json:"path"`
	Suffixes []string `json:"suffixes,omitempty"`
	Query    string   `json:"query,omitempty"`
}{
	{Path: "/", Query: ""},
	{Path: "/convert", Suffixes: []string{".json", ".html", ".md"}, Query: "time=2026-12-09T09:00:00&from=America/Los_Angeles&to=Europe/London"},
}

func renderIndex(typ, base string) []byte {
	switch typ {
	case mimeJSON:
		out, _ := json.Marshal(map[string]any{
			"name": "webtzconv", "version": wsfn.Version, "base_url": base, "endpoints": indexEndpoints,
		})
		return append(out, '\n')
	case mimeHTML:
		return []byte(fmt.Sprintf(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>webtzconv</title></head>
<body>
<h1>webtzconv</h1>
<p>A time zone conversion web service. Base URL: <code>%s</code></p>
<ul>
<li><code>GET /convert?time=2026-12-09T09:00:00&amp;from=America/Los_Angeles&amp;to=Europe/London</code>
(also <code>/convert.json</code>, <code>/convert.html</code>, <code>/convert.md</code>)</li>
</ul>
</body></html>
`, html.EscapeString(base)))
	}
	return []byte(fmt.Sprintf("# webtzconv\n\nA time zone conversion web service.\n\nBase URL: %s\n\n"+
		"- `GET /convert?time=2026-12-09T09:00:00&from=America/Los_Angeles&to=Europe/London`\n"+
		"  (also `/convert.json`, `/convert.html`, `/convert.md`)\n", codeSpan(base)))
}

func renderError(typ string, status int, message string) []byte {
	switch typ {
	case mimeHTML:
		return []byte(fmt.Sprintf("<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><title>%d</title></head>\n<body>\n<h1>%d %s</h1>\n<p>%s</p>\n</body></html>\n",
			status, status, html.EscapeString(http.StatusText(status)), html.EscapeString(message)))
	case mimeMarkdown:
		return []byte(fmt.Sprintf("# %d %s\n\n%s\n", status, http.StatusText(status), codeSpan(message)))
	}
	out, _ := json.Marshal(map[string]any{"error": map[string]any{"status": status, "message": message}})
	return append(out, '\n')
}
