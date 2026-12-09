// webtzconv_test.go - tests for webtzconv, written first and run RED.
// See agents/projects/wsfn/plans/webtzconv.md.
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
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/caltechlibrary/wsfn"
)

const (
	typeMD   = "text/markdown"
	typeHTML = "text/html"
	typeJSON = "application/json"

	// the Content-Type values webtzconv sends
	ctMD   = "text/markdown; charset=utf-8"
	ctHTML = "text/html; charset=utf-8"
	ctJSON = "application/json"

	self = "127.0.0.1:8001"
)

var offers = []string{typeMD, typeHTML, typeJSON}

// ---------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------

// fixedNow replaces the clock for a test.
func fixedNow(t *testing.T, at time.Time) {
	t.Helper()
	old := now
	now = func() time.Time { return at }
	t.Cleanup(func() { now = old })
}

// ask sends a request to the handler as a client that used the address the
// service listens on.
func ask(t *testing.T, method, target string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://"+self+target, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	newHandler(self).ServeHTTP(rr, req)
	return rr
}

type zoneTime struct {
	Zone         string `json:"zone"`
	Time         string `json:"time"`
	Offset       string `json:"offset"`
	Abbreviation string `json:"abbreviation"`
}

type conversion struct {
	From zoneTime   `json:"from"`
	To   []zoneTime `json:"to"`
}

// convertJSON asks for a conversion as JSON and decodes it.
func convertJSON(t *testing.T, query string) conversion {
	t.Helper()
	rr := ask(t, "GET", "/convert?"+query, map[string]string{"Accept": typeJSON})
	if rr.Code != 200 {
		t.Fatalf("convert?%s: status %d, body %q", query, rr.Code, rr.Body.String())
	}
	var c conversion
	if err := json.Unmarshal(rr.Body.Bytes(), &c); err != nil {
		t.Fatalf("convert?%s: not JSON: %v, %q", query, err, rr.Body.String())
	}
	return c
}

type apiError struct {
	Error struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
	} `json:"error"`
}

func errorOf(t *testing.T, rr *httptest.ResponseRecorder) apiError {
	t.Helper()
	var e apiError
	if err := json.Unmarshal(rr.Body.Bytes(), &e); err != nil {
		t.Fatalf("an error body must be JSON for an Accept of JSON: %v, %q", err, rr.Body.String())
	}
	return e
}

// ---------------------------------------------------------------------
// 1. negotiation
// ---------------------------------------------------------------------

func TestNegotiate(t *testing.T) {
	tests := []struct {
		accept string
		want   string // "" is not acceptable
	}{
		{"", typeMD},
		{"*/*", typeMD},
		{typeJSON, typeJSON},
		{typeHTML, typeHTML},
		{typeMD, typeMD},
		{"TEXT/HTML", typeHTML},
		{"Application/JSON", typeJSON},
		{"text/*", typeMD},
		{"application/*", typeJSON},
		{"text/html, application/json;q=0.5", typeHTML},
		{"application/json, text/html;q=0.5", typeJSON},
		{"text/html;q=0.9, application/json;q=0.9", typeHTML}, // a tie goes to the server's order
		{"application/json;q=0.9, text/html;q=0.9", typeHTML},
		{"text/*;q=0.5, text/html;q=0.1", typeMD}, // the specific range decides for html
		{"text/html, */*;q=0.1", typeHTML},
		{"application/json;q=0", ""},
		{"*/*;q=0", ""},
		{"text/html;q=0, application/json", typeJSON},
		{"image/png", ""},
		{"image/png, */*;q=0.1", typeMD},
		{"text/markdown; charset=utf-8", typeMD},
		{"text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8", typeHTML},
		{"text/html;q=abc, application/json", typeJSON}, // a range with a bad q is ignored
		{"text/html;q=abc", ""},
		{"*/html", ""}, // not a range: it must not become */*
		{"*/html, application/json", typeJSON},
		{"  ", typeMD},                               // white space only is an absent header
		{"text/*;q=0.5, text/html;q=2", typeMD},      // q above 1: the range is ignored
		{"text/*;q=0.5, text/markdown;q=-1", typeMD}, // a negative q: ignored, not "excluded"
		{"application/*;q=0.9, application/json;q=0.1, text/html;q=0.5", typeHTML}, // the specific range beats the wildcard even with a lower q
		{"application/json;q=0.1, application/*;q=0.9, text/html;q=0.5", typeHTML}, // in either order
		{"text/html;q=0.1, text/html;q=0.9, application/json;q=0.5", typeHTML},     // the same range twice: the higher q
		{"text/html ; q=0.3 , application/json ; q=0.7", typeJSON},                 // spaces around the separators
	}
	for _, tt := range tests {
		t.Run(tt.accept, func(t *testing.T) {
			got, ok := negotiate(tt.accept, offers)
			if tt.want == "" {
				if ok {
					t.Errorf("Accept %q: want 406, chose %q", tt.accept, got)
				}
				return
			}
			if !ok || got != tt.want {
				t.Errorf("Accept %q: chose %q (ok=%v), want %q", tt.accept, got, ok, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------
// 2. conversions
// ---------------------------------------------------------------------

func TestConvertWinterAndSummer(t *testing.T) {
	c := convertJSON(t, "time=2026-12-09T09:00:00&from=America/Los_Angeles&to=Europe/London")
	if c.From != (zoneTime{"America/Los_Angeles", "2026-12-09T09:00:00-08:00", "-08:00", "PST"}) {
		t.Errorf("from = %+v", c.From)
	}
	if len(c.To) != 1 || c.To[0] != (zoneTime{"Europe/London", "2026-12-09T17:00:00Z", "+00:00", "GMT"}) {
		t.Errorf("to = %+v", c.To)
	}
	c = convertJSON(t, "time=2026-07-01T09:00:00&from=America/Los_Angeles&to=Europe/London")
	if c.From != (zoneTime{"America/Los_Angeles", "2026-07-01T09:00:00-07:00", "-07:00", "PDT"}) {
		t.Errorf("summer from = %+v", c.From)
	}
	if len(c.To) != 1 || c.To[0] != (zoneTime{"Europe/London", "2026-07-01T17:00:00+01:00", "+01:00", "BST"}) {
		t.Errorf("summer to = %+v", c.To)
	}
}

func TestConvertSeveralTargetsKeepOrder(t *testing.T) {
	c := convertJSON(t, "time=2026-12-09T09:00:00&from=America/Los_Angeles&to=Asia/Tokyo,Europe/London")
	if len(c.To) != 2 || c.To[0].Zone != "Asia/Tokyo" || c.To[1].Zone != "Europe/London" {
		t.Fatalf("to = %+v, want Tokyo then London", c.To)
	}
	if c.To[0] != (zoneTime{"Asia/Tokyo", "2026-12-10T02:00:00+09:00", "+09:00", "JST"}) {
		t.Errorf("tokyo = %+v (the next day)", c.To[0])
	}
}

func TestConvertTimeWithOffset(t *testing.T) {
	c := convertJSON(t, "time=2026-12-09T17:00:00Z&to=America/Los_Angeles")
	if c.From.Time != "2026-12-09T17:00:00Z" || c.From.Offset != "+00:00" || c.From.Zone != "UTC" {
		t.Errorf("from = %+v, want the zone UTC for a Z", c.From)
	}
	if len(c.To) != 1 || c.To[0].Time != "2026-12-09T09:00:00-08:00" {
		t.Errorf("to = %+v", c.To)
	}
	c = convertJSON(t, "time=2026-12-09T18:00:00%2B01:00&to=America/Los_Angeles") // a + in a query is %2B
	if len(c.To) != 1 || c.To[0].Time != "2026-12-09T09:00:00-08:00" {
		t.Errorf("an explicit +01:00: to = %+v", c.To)
	}
	if c.From.Zone != "" || c.From.Offset != "+01:00" || c.From.Time != "2026-12-09T18:00:00+01:00" {
		t.Errorf("an explicit +01:00 names no zone: from = %+v", c.From)
	}
}

func TestConvertDefaultFromIsUTC(t *testing.T) {
	c := convertJSON(t, "time=2026-12-09T09:00:00&to=Asia/Tokyo")
	if c.From.Zone != "UTC" || c.From.Time != "2026-12-09T09:00:00Z" {
		t.Errorf("from = %+v", c.From)
	}
	if len(c.To) != 1 || c.To[0].Time != "2026-12-09T18:00:00+09:00" {
		t.Errorf("to = %+v", c.To)
	}
}

func TestConvertLocalTimeForms(t *testing.T) {
	for _, form := range []string{"2026-12-09T09:00:00", "2026-12-09T09:00", "2026-12-09%2009:00:00", "2026-12-09%2009:00"} {
		c := convertJSON(t, "time="+form+"&from=America/Los_Angeles&to=Europe/London")
		if len(c.To) != 1 || c.To[0].Time != "2026-12-09T17:00:00Z" {
			t.Errorf("time=%s: to = %+v", form, c.To)
		}
	}
}

func TestConvertOmittedTimeIsNow(t *testing.T) {
	fixedNow(t, time.Date(2026, 12, 9, 17, 0, 0, 0, time.UTC))
	c := convertJSON(t, "to=America/Los_Angeles")
	if c.From.Time != "2026-12-09T17:00:00Z" || len(c.To) != 1 || c.To[0].Time != "2026-12-09T09:00:00-08:00" {
		t.Errorf("now: from %+v to %+v", c.From, c.To)
	}
}

// ---------------------------------------------------------------------
// 3. errors
// ---------------------------------------------------------------------

func TestConvertErrors(t *testing.T) {
	tests := []struct {
		name, query, mention string
	}{
		{"not a time", "time=tomorrow&to=Europe/London", "tomorrow"},
		{"impossible date", "time=2026-02-30T09:00:00&to=Europe/London", "2026-02-30"},
		{"unknown from zone", "time=2026-12-09T09:00:00&from=Mars/Olympus&to=Europe/London", "Mars/Olympus"},
		{"unknown to zone", "time=2026-12-09T09:00:00&to=Europe/London,Mars/Olympus", "Mars/Olympus"},
		{"missing to", "time=2026-12-09T09:00:00", "to"},
		{"empty to", "time=2026-12-09T09:00:00&to=", "to"},
		{"offset and from", "time=2026-12-09T17:00:00Z&from=Europe/London&to=Asia/Tokyo", "from"},
		{"zone name that is a path", "time=2026-12-09T09:00:00&to=../../etc/passwd", "../../etc/passwd"},
		{"absolute zone path", "time=2026-12-09T09:00:00&to=/etc/localtime", "/etc/localtime"},
		{"spring forward gap", "time=2026-03-08T02:30:00&from=America/Los_Angeles&to=UTC", "does not exist"},
		{"fall back ambiguity", "time=2026-11-01T01:30:00&from=America/Los_Angeles&to=UTC", "happens twice"},
		{"london gap", "time=2026-03-29T01:30:00&from=Europe/London&to=UTC", "does not exist"},
		{"the server's own zone", "time=2026-12-09T09:00:00&to=Local", "Local"},
		{"the server's own zone as from", "time=2026-12-09T09:00:00&from=Local&to=UTC", "Local"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := ask(t, "GET", "/convert?"+tt.query, map[string]string{"Accept": typeJSON})
			if rr.Code != 400 {
				t.Fatalf("status %d, want 400, body %q", rr.Code, rr.Body.String())
			}
			e := errorOf(t, rr)
			if e.Error.Status != 400 || !strings.Contains(e.Error.Message, tt.mention) {
				t.Errorf("error = %+v, want a message that mentions %q", e.Error, tt.mention)
			}
		})
	}
}

// Before standard time was adopted a zone's offset could have seconds (local
// mean time, +12:13:48 at Chatham). RFC 3339 cannot write that: the time it
// prints would be up to a minute off the instant, so the service refuses
// rather than print a wrong time (found by FuzzConvert).
func TestConvertRefusesOffsetsThatAreNotWholeMinutes(t *testing.T) {
	for _, query := range []string{
		"time=1800-01-01T00:00:00&from=Pacific/Chatham&to=UTC", // from
		"time=1800-01-01T00:00:00Z&to=Pacific/Chatham",         // to
		"time=1800-01-01T00:00:00Z&to=Asia/Kolkata,UTC",        // one of several
	} {
		rr := ask(t, "GET", "/convert?"+query, map[string]string{"Accept": typeJSON})
		if rr.Code != 400 {
			t.Errorf("%s: status %d, want 400, body %q", query, rr.Code, rr.Body.String())
			continue
		}
		if m := errorOf(t, rr).Error.Message; !strings.Contains(m, "whole number of minutes") {
			t.Errorf("%s: message %q should say the offset is not a whole number of minutes", query, m)
		}
	}
	// A date after standard time is fine.
	if c := convertJSON(t, "time=2026-12-09T00:00:00Z&to=Pacific/Chatham"); len(c.To) != 1 || c.To[0].Offset != "+13:45" {
		t.Errorf("Chatham today: %+v", c.To)
	}
}

func TestConvertTrimsTheZoneNames(t *testing.T) {
	c := convertJSON(t, "time=2026-12-09T09:00:00&to=Asia/Tokyo,%20Europe/London%20,,")
	if len(c.To) != 2 || c.To[0].Zone != "Asia/Tokyo" || c.To[1].Zone != "Europe/London" {
		t.Errorf("to = %+v, want Tokyo and London with the spaces and empty names dropped", c.To)
	}
}

func TestCodeSpan(t *testing.T) {
	for in, want := range map[string]string{
		"plain":    "`plain`",
		"a`b":      "``a`b``",
		"a``b`c":   "```a``b`c```",
		"`x":       "`` `x ``",
		"x`":       "`` x` ``",
		"":         "``",
		"<script>": "`<script>`",
	} {
		if got := codeSpan(in); got != want {
			t.Errorf("codeSpan(%q) = %q, want %q", in, got, want)
		}
	}
}

// The Link header holds the raw query, so a query with a character that does
// not belong in a header gets no Link headers; the answer is still sent.
func TestLinkLeftOutForAnUnsafeQuery(t *testing.T) {
	for _, raw := range []string{"to=UTC&x=>", "to=UTC&x=<", "to=UTC&x=\"", "to=UTC&x=\\", "to=UTC&x= y", "to=UTC&x=\x01", "to=UTC&x=\u00e9"} {
		req := &http.Request{Method: "GET", URL: &url.URL{Path: "/convert", RawQuery: raw}, Host: self, Header: http.Header{"Accept": {typeJSON}}}
		rr := httptest.NewRecorder()
		newHandler(self).ServeHTTP(rr, req)
		if rr.Code != 200 || len(rr.Header().Values("Link")) != 0 {
			t.Errorf("query %q: status %d, Link %q; want 200 and no Link", raw, rr.Code, rr.Header().Values("Link"))
		}
	}
	// And a plain query keeps its Link headers (the guard is not shut).
	if rr := ask(t, "GET", "/convert?to=UTC", nil); len(rr.Header().Values("Link")) != 3 {
		t.Errorf("a plain query: Link %q, want three", rr.Header().Values("Link"))
	}
}

// ---------------------------------------------------------------------
// 4. representations, headers, methods, paths
// ---------------------------------------------------------------------

const q1 = "time=2026-12-09T09:00:00&from=America/Los_Angeles&to=Europe/London"

func TestSuffixBeatsAccept(t *testing.T) {
	tests := []struct{ path, accept, ct string }{
		{"/convert.json?" + q1, typeHTML, ctJSON},
		{"/convert.html?" + q1, typeJSON, ctHTML},
		{"/convert.md?" + q1, typeJSON, ctMD},
		{"/convert.json?" + q1, "", ctJSON},
	}
	for _, tt := range tests {
		hdr := map[string]string{}
		if tt.accept != "" {
			hdr["Accept"] = tt.accept
		}
		rr := ask(t, "GET", tt.path, hdr)
		if rr.Code != 200 || rr.Header().Get("Content-Type") != tt.ct {
			t.Errorf("%s Accept %q: status %d type %q, want %q", tt.path, tt.accept, rr.Code, rr.Header().Get("Content-Type"), tt.ct)
		}
	}
}

func TestNegotiatedAnswer(t *testing.T) {
	md := ask(t, "GET", "/convert?"+q1, nil) // no Accept: the default
	if md.Code != 200 || md.Header().Get("Content-Type") != ctMD {
		t.Fatalf("default: status %d type %q", md.Code, md.Header().Get("Content-Type"))
	}
	for _, want := range []string{"Europe/London", "2026-12-09T17:00:00Z", "America/Los_Angeles", "|"} {
		if !strings.Contains(md.Body.String(), want) {
			t.Errorf("markdown lacks %q:\n%s", want, md.Body.String())
		}
	}
	html := ask(t, "GET", "/convert?"+q1, map[string]string{"Accept": typeHTML})
	if html.Header().Get("Content-Type") != ctHTML || !strings.Contains(html.Body.String(), "<table") ||
		!strings.Contains(html.Body.String(), "2026-12-09T17:00:00Z") {
		t.Errorf("html: type %q body %q", html.Header().Get("Content-Type"), html.Body.String())
	}
	js := ask(t, "GET", "/convert?"+q1, map[string]string{"Accept": typeJSON})
	if js.Header().Get("Content-Type") != ctJSON {
		t.Errorf("json: type %q", js.Header().Get("Content-Type"))
	}
	for _, rr := range []*httptest.ResponseRecorder{md, html, js} {
		if rr.Header().Get("Vary") != "Accept" {
			t.Errorf("Vary = %q, want Accept", rr.Header().Get("Vary"))
		}
		link := strings.Join(rr.Header().Values("Link"), ", ")
		for _, want := range []string{
			`<convert.json?` + q1 + `>; rel="alternate"; type="application/json"`,
			`<convert.html?` + q1 + `>; rel="alternate"; type="text/html"`,
			`<convert.md?` + q1 + `>; rel="alternate"; type="text/markdown"`,
		} {
			if !strings.Contains(link, want) {
				t.Errorf("Link lacks %s\n got %s", want, link)
			}
		}
		if rr.Header().Get("Server") != "webtzconv/"+wsfn.Version {
			t.Errorf("Server = %q", rr.Header().Get("Server"))
		}
	}
}

func TestNotAcceptable(t *testing.T) {
	rr := ask(t, "GET", "/convert?"+q1, map[string]string{"Accept": "image/png"})
	if rr.Code != 406 {
		t.Fatalf("status %d, want 406", rr.Code)
	}
	if rr.Header().Get("Content-Type") != ctJSON {
		t.Errorf("a 406 body is JSON, got %q", rr.Header().Get("Content-Type"))
	}
	if e := errorOf(t, rr); e.Error.Status != 406 || e.Error.Message == "" {
		t.Errorf("error = %+v", e.Error)
	}
}

func TestErrorsAreNegotiatedToo(t *testing.T) {
	rr := ask(t, "GET", "/convert?time=tomorrow&to=Europe/London", map[string]string{"Accept": typeHTML})
	if rr.Code != 400 || rr.Header().Get("Content-Type") != ctHTML || !strings.Contains(rr.Body.String(), "tomorrow") {
		t.Errorf("html error: status %d type %q body %q", rr.Code, rr.Header().Get("Content-Type"), rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "<script") {
		t.Error("html output must escape what the client sent")
	}
	rr = ask(t, "GET", "/convert?time=%3Cscript%3Ealert(1)%3C/script%3E&to=Europe/London", map[string]string{"Accept": typeHTML})
	if strings.Contains(rr.Body.String(), "<script>") {
		t.Errorf("a client's markup reached the page unescaped: %q", rr.Body.String())
	}
}

func TestMethods(t *testing.T) {
	rr := ask(t, "POST", "/convert?"+q1, nil)
	if rr.Code != 405 || rr.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST: status %d Allow %q", rr.Code, rr.Header().Get("Allow"))
	}
	get := ask(t, "GET", "/convert?"+q1, map[string]string{"Accept": typeJSON})
	head := ask(t, "HEAD", "/convert?"+q1, map[string]string{"Accept": typeJSON})
	if head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("Content-Type") != get.Header().Get("Content-Type") {
		t.Errorf("HEAD: status %d, %d body bytes, type %q", head.Code, head.Body.Len(), head.Header().Get("Content-Type"))
	}
}

func TestUnknownPaths(t *testing.T) {
	for _, p := range []string{"/nope", "/convert/", "/convertx", "/convert.xml", "/convert.json/x", "/convert.JSON", "/index.html", "//convert"} {
		rr := ask(t, "GET", p+"?"+q1, map[string]string{"Accept": typeJSON})
		if rr.Code != 404 {
			t.Errorf("%s: status %d, want 404", p, rr.Code)
		}
	}
}

// ---------------------------------------------------------------------
// 5. the Host check
// ---------------------------------------------------------------------

func askHost(t *testing.T, listening, host, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("GET", "http://placeholder"+path, nil)
	req.Host = host
	rr := httptest.NewRecorder()
	newHandler(listening).ServeHTTP(rr, req)
	return rr
}

func TestHostCheck(t *testing.T) {
	for _, host := range []string{"127.0.0.1:8001", "localhost:8001", "LOCALHOST:8001", "[::1]:8001"} {
		if rr := askHost(t, "127.0.0.1:8001", host, "/convert.json?"+q1); rr.Code != 200 {
			t.Errorf("Host %q: status %d, want 200", host, rr.Code)
		}
	}
	for _, host := range []string{"example.org", "127.0.0.1:9", "localhost", "127.0.0.1:8001.evil.example", "evil.example:8001", ""} {
		for _, p := range []string{"/", "/convert.json?" + q1, "/nope"} {
			rr := askHost(t, "127.0.0.1:8001", host, p)
			if rr.Code != 421 {
				t.Errorf("Host %q %s: status %d, want 421", host, p, rr.Code)
			}
		}
	}
	// Listening on a name: only that name.
	if rr := askHost(t, "tz.example.org:8001", "tz.example.org:8001", "/"); rr.Code != 200 {
		t.Errorf("its own name: status %d", rr.Code)
	}
	if rr := askHost(t, "tz.example.org:8001", "TZ.Example.Org:8001", "/"); rr.Code != 200 {
		t.Errorf("its own name in another case: status %d", rr.Code)
	}
	if rr := askHost(t, "tz.example.org:8001", "localhost:8001", "/"); rr.Code != 421 {
		t.Errorf("localhost when listening on a name: status %d, want 421", rr.Code)
	}
	// On port 80 a client leaves the port out of Host.
	if rr := askHost(t, "tz.example.org:80", "tz.example.org", "/"); rr.Code != 200 {
		t.Errorf("port 80 without the port in Host: status %d, want 200", rr.Code)
	}
	if rr := askHost(t, "tz.example.org:8001", "tz.example.org", "/"); rr.Code != 421 {
		t.Errorf("another port without the port in Host: status %d, want 421", rr.Code)
	}
}

// ---------------------------------------------------------------------
// 6. the index page and the base URL
// ---------------------------------------------------------------------

func baseURL(t *testing.T, hdr map[string]string) string {
	t.Helper()
	hdr["Accept"] = typeJSON
	rr := ask(t, "GET", "/", hdr)
	if rr.Code != 200 {
		t.Fatalf("/: status %d, body %q", rr.Code, rr.Body.String())
	}
	var v struct {
		BaseURL string `json:"base_url"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &v); err != nil {
		t.Fatalf("/: %v, %q", err, rr.Body.String())
	}
	return v.BaseURL
}

func TestIndexBaseURL(t *testing.T) {
	tests := []struct {
		name string
		hdr  map[string]string
		want string
	}{
		{"from Host", map[string]string{}, "http://127.0.0.1:8001"},
		{"forwarded host and proto", map[string]string{"X-Forwarded-Host": "front.example.org", "X-Forwarded-Proto": "https"}, "https://front.example.org"},
		{"forwarded host with a port", map[string]string{"X-Forwarded-Host": "front.example.org:8080", "X-Forwarded-Proto": "http"}, "http://front.example.org:8080"},
		{"forwarded host alone", map[string]string{"X-Forwarded-Host": "front.example.org"}, "http://front.example.org"},
		{"a list takes the first", map[string]string{"X-Forwarded-Host": "a.example.org, b.example.org", "X-Forwarded-Proto": "https, http"}, "https://a.example.org"},
		{"a host with a path is ignored", map[string]string{"X-Forwarded-Host": "evil.example.org/x"}, "http://127.0.0.1:8001"},
		{"a host with a space is ignored", map[string]string{"X-Forwarded-Host": "evil example.org"}, "http://127.0.0.1:8001"},
		{"a host with markup is ignored", map[string]string{"X-Forwarded-Host": "\"><script>"}, "http://127.0.0.1:8001"},
		{"a bad proto is ignored", map[string]string{"X-Forwarded-Proto": "javascript"}, "http://127.0.0.1:8001"},
		{"proto in capitals", map[string]string{"X-Forwarded-Proto": "HTTPS"}, "https://127.0.0.1:8001"},
		{"a port of six digits is ignored", map[string]string{"X-Forwarded-Host": "front.example.org:123456"}, "http://127.0.0.1:8001"},
		{"a port that is not a number is ignored", map[string]string{"X-Forwarded-Host": "front.example.org:http"}, "http://127.0.0.1:8001"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := baseURL(t, tt.hdr); got != tt.want {
				t.Errorf("base_url = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIndexIsNegotiatedAndMentionsTheService(t *testing.T) {
	md := ask(t, "GET", "/", nil)
	if md.Code != 200 || md.Header().Get("Content-Type") != ctMD || !strings.Contains(md.Body.String(), "webtzconv") ||
		!strings.Contains(md.Body.String(), "http://127.0.0.1:8001") || !strings.Contains(md.Body.String(), "/convert") {
		t.Errorf("markdown index: status %d type %q body %q", md.Code, md.Header().Get("Content-Type"), md.Body.String())
	}
	html := ask(t, "GET", "/", map[string]string{"Accept": typeHTML, "X-Forwarded-Host": "\"><script>alert(1)</script>"})
	if html.Header().Get("Content-Type") != ctHTML || strings.Contains(html.Body.String(), "<script>alert") {
		t.Errorf("html index: type %q, body %q", html.Header().Get("Content-Type"), html.Body.String())
	}
}

// ---------------------------------------------------------------------
// 7. the command line
// ---------------------------------------------------------------------

func runTzconv(args ...string) (int, string, string) {
	var out, eout bytes.Buffer
	code := run(append([]string{"webtzconv"}, args...), strings.NewReader(""), &out, &eout)
	return code, out.String(), eout.String()
}

func TestVersionAndLicenseForms(t *testing.T) {
	for _, args := range [][]string{{"-version"}, {"version"}} {
		code, out, eout := runTzconv(args...)
		if code != 0 || eout != "" || out != "webtzconv "+wsfn.Version+" "+wsfn.ReleaseHash+"\n" {
			t.Errorf("%v: code %d out %q err %q", args, code, out, eout)
		}
	}
	for _, args := range [][]string{{"-license"}, {"license"}} {
		code, out, eout := runTzconv(args...)
		if code != 0 || eout != "" || out != wsfn.LicenseText {
			t.Errorf("%v: code %d, license text differs (%d bytes), err %q", args, code, len(out), eout)
		}
	}
}

func TestHelpForms(t *testing.T) {
	for _, args := range [][]string{{"-help"}, {"help"}} {
		code, out, eout := runTzconv(args...)
		if code != 0 || eout != "" || !strings.HasPrefix(out, "% webtzconv(1) webtzconv user manual") || !strings.Contains(out, "\n# NAME\n") {
			t.Errorf("%v: code %d, err %q, out %q", args, code, eout, out[:min(len(out), 60)])
		}
	}
	if code, out, _ := runTzconv("help", "topics"); code != 0 || !strings.Contains(out, "api") || !strings.Contains(out, "content_negotiation") {
		t.Errorf("help topics: code %d, out %q", code, out)
	}
	if code, _, eout := runTzconv("help", "nosuchtopic"); code != 2 || eout == "" {
		t.Errorf("help nosuchtopic: code %d, err %q, want 2 and a message", code, eout)
	}
}

func TestUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"unknown flag", []string{"-nosuchflag"}},
		{"-quiet is not an option", []string{"-quiet"}},
		{"-o is not an option", []string{"-o", "x"}},
		{"a word that is not a URL", []string{"frobnicate"}},
		{"two URLs", []string{"http://localhost:8001", "http://localhost:8002"}},
		{"https", []string{"https://localhost:8443"}},
		{"another scheme", []string{"ftp://localhost:21"}},
		{"a path in the URL", []string{"http://localhost:8001/tz"}},
		{"a query in the URL", []string{"http://localhost:8001?a=b"}},
		{"a bad port", []string{"http://localhost:99999"}},
		{"a fragment in the URL", []string{"http://localhost:8001#top"}},
		{"a login in the URL", []string{"http://user:secret@localhost:8001"}},
		{"version takes no words", []string{"version", "extra"}},
		{"license takes no words", []string{"license", "extra"}},
		{"a port that is not a number", []string{"http://localhost:http"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, eout := runTzconv(tt.args...)
			if code != 2 || eout == "" || out != "" {
				t.Errorf("code %d, stdout %q, stderr %q; want 2, nothing on stdout and a message", code, out, eout)
			}
		})
	}
	if _, _, eout := runTzconv("https://localhost:8443"); !strings.Contains(eout, "webserver") {
		t.Errorf("an https URL should say to put the service behind webserver, got %q", eout)
	}
}

func TestPortInUseIs75(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("cannot listen:", err)
	}
	defer l.Close()
	if code, _, eout := runTzconv("http://" + l.Addr().String()); code != 75 {
		t.Errorf("code %d, want 75 (a port in use may be free later), stderr %q", code, eout)
	}
}

func TestListenAddress(t *testing.T) {
	tests := []struct {
		args       []string
		host, port string
	}{
		{nil, "localhost", "8001"},
		{[]string{"http://localhost:9090"}, "localhost", "9090"},
		{[]string{"http://127.0.0.1:0"}, "127.0.0.1", "0"},
		{[]string{"http://tz.example.org:8001"}, "tz.example.org", "8001"},
		{[]string{"http://tz.example.org"}, "tz.example.org", "80"},
		{[]string{"http://[::1]:8001"}, "::1", "8001"},
	}
	for _, tt := range tests {
		host, port, err := listenAddress(tt.args)
		if err != nil || host != tt.host || port != tt.port {
			t.Errorf("%v: got %q %q %v, want %q %q", tt.args, host, port, err, tt.host, tt.port)
		}
	}
	for _, args := range [][]string{{"https://localhost"}, {"http://a:1/x"}, {"a", "b"}, {"nonsense"}, {"http://a:1#x"}, {"http://u:p@a:1"}} {
		if _, _, err := listenAddress(args); err == nil || wsfn.ExitCode(err) != 2 {
			t.Errorf("%v: want a usage error (exit 2), got %v", args, err)
		}
	}
}
