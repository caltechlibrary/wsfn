// webtzconv_fuzz_test.go - fuzz tests: everything webtzconv reads from a client
// is third party text (Accept, the query, Host and the forwarded headers).
// Run one for a while with, for example,
//
//	go test -run '^$' -fuzz FuzzHandler -fuzztime=30s ./cmd/webtzconv
//
// Without -fuzz they run their seed corpus as ordinary tests.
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
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// FuzzNegotiate checks negotiate never panics, only ever chooses one of the
// offers, and gives an absent header the first offer.
func FuzzNegotiate(f *testing.F) {
	for _, seed := range []string{
		"", "*/*", "text/html", "application/json;q=0", "text/*;q=0.5, text/html;q=0.1",
		"text/html;q=abc", ",,,", ";;;", "text/html;q=", "/", "*/", "/*", "a/b/c", "*/html",
		"text/html;q=1e-3", "text/html;q=NaN", "text/html;q=Inf", "text/html;q=-1", "text/html;q=2",
		"TEXT/HTML ; Q=0.5 ,\tapplication/json", "text/html;q=0.5;q=0.9", "text/html;;q=0.9",
		strings.Repeat("text/html,", 500),
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, accept string) {
		got, ok := negotiate(accept, offerOrder)
		if !ok {
			if got != "" {
				t.Fatalf("%q: not acceptable but chose %q", accept, got)
			}
			if strings.TrimSpace(accept) == "" {
				t.Fatalf("%q: an absent Accept must accept the first offer", accept)
			}
			return
		}
		found := false
		for _, o := range offerOrder {
			found = found || o == got
		}
		if !found {
			t.Fatalf("%q: chose %q, which is not an offer", accept, got)
		}
		if strings.TrimSpace(accept) == "" && got != offerOrder[0] {
			t.Fatalf("%q: an absent Accept chose %q, want %q", accept, got, offerOrder[0])
		}
	})
}

var offsetPattern = regexp.MustCompile(`^[+-][0-9]{2}:[0-9]{2}$`)

// FuzzConvert checks convert never panics on any time, from and to, and that
// when it succeeds every time it reports is RFC 3339, every offset is of the
// +hh:mm form, there is one result for each zone asked for, and the same
// instant is described in every zone.
func FuzzConvert(f *testing.F) {
	type seed struct{ time, from, to string }
	for _, s := range []seed{
		{"2026-12-09T09:00:00", "America/Los_Angeles", "Europe/London"},
		{"2026-03-08T02:30:00", "America/Los_Angeles", "UTC"},
		{"2026-11-01T01:30:00", "America/Los_Angeles", "UTC"},
		{"2026-12-09T17:00:00Z", "", "Asia/Tokyo,Europe/London"},
		{"2026-12-09T18:00:00+01:00", "", "UTC"},
		{"", "", "UTC"},
		{"2026-02-30T09:00:00", "UTC", "UTC"},
		{"0000-01-01T00:00:00", "Asia/Kolkata", "Pacific/Chatham"},
		{"9999-12-31T23:59:59", "Pacific/Kiritimati", "Pacific/Pago_Pago"},
		{"2026-12-09 09:00", "Antarctica/Troll", "Australia/Lord_Howe"},
		{"2026-12-09T09:00:00", "Local", "UTC"},
		{"2026-12-09T09:00:00", "../../etc/passwd", "UTC"},
		{"2026-12-09T09:00:00", "UTC", ",,,"},
		{"2026-12-09T09:00:00", "UTC", "UTC,,UTC"},
		{"2026-12-09T09:00:00.123456789Z", "", "UTC"},
		{"\x00", "\x00", "\x00"},
	} {
		f.Add(s.time, s.from, s.to)
	}
	f.Fuzz(func(t *testing.T, tm, from, to string) {
		res, bad := convert(url.Values{"time": {tm}, "from": {from}, "to": {to}})
		if bad != nil {
			if bad.Error() == "" {
				t.Fatal("an error with no message")
			}
			return
		}
		want := 0
		for _, name := range strings.Split(to, ",") {
			if strings.TrimSpace(name) != "" {
				want++
			}
		}
		if len(res.To) != want || want == 0 {
			t.Fatalf("%d results for %d zones asked for (to=%q)", len(res.To), want, to)
		}
		instant, err := time.Parse(time.RFC3339, res.From.Time)
		if err != nil {
			t.Fatalf("from.time %q is not RFC 3339: %v", res.From.Time, err)
		}
		if !offsetPattern.MatchString(res.From.Offset) {
			t.Fatalf("from.offset %q", res.From.Offset)
		}
		for _, z := range res.To {
			got, err := time.Parse(time.RFC3339, z.Time)
			if err != nil {
				t.Fatalf("to.time %q is not RFC 3339: %v", z.Time, err)
			}
			if !got.Equal(instant) {
				t.Fatalf("%s is %s, not the instant %s", z.Zone, z.Time, res.From.Time)
			}
			if !offsetPattern.MatchString(z.Offset) || z.Zone == "" || z.Abbreviation == "" {
				t.Fatalf("incomplete answer for a zone: %+v", z)
			}
		}
	})
}

// FuzzHandler throws any method, path, query, Host, Accept and forwarded
// headers at the handler. It must never panic, always answer with a status the
// documentation lists and one of the three types, never send a header value
// with a line break, and never put a client's markup in an HTML page
// unescaped.
func FuzzHandler(f *testing.F) {
	f.Add("GET", "/convert", q1, "127.0.0.1:8001", "application/json", "front.example.org", "https")
	f.Add("GET", "/convert.html", "time=%3Cscript%3E&to=UTC", "127.0.0.1:8001", "", "", "")
	f.Add("GET", "/", "", "127.0.0.1:8001", "text/html", "\"><script>alert(1)</script>", "javascript")
	f.Add("POST", "/convert", "", "127.0.0.1:8001", "", "", "")
	f.Add("GET", "/nope", "", "evil.example", "image/png", "", "")
	f.Add("HEAD", "/convert.md", "to=UTC", "localhost:8001", "text/markdown", "a, b", "http, https")
	f.Add("GET", "//convert", "to=UTC", "[::1]:8001", "*/*", "[::1]:8080", "https")
	f.Add("GET", "/convert", "to=UTC\r\nX-Evil: 1", "127.0.0.1:8001", "", "", "")
	h := newHandler("127.0.0.1:8001")
	statuses := map[int]bool{200: true, 400: true, 404: true, 405: true, 406: true, 421: true}
	types := map[string]bool{ctMD: true, ctHTML: true, ctJSON: true}
	f.Fuzz(func(t *testing.T, method, path, rawQuery, host, accept, xfh, xfp string) {
		if method != "GET" && method != "HEAD" && method != "POST" && method != "PUT" && method != "DELETE" && method != "OPTIONS" {
			return
		}
		req := &http.Request{
			Method: method,
			URL:    &url.URL{Path: path, RawQuery: rawQuery},
			Host:   host,
			Header: http.Header{},
		}
		for k, v := range map[string]string{"Accept": accept, "X-Forwarded-Host": xfh, "X-Forwarded-Proto": xfp} {
			if v != "" {
				req.Header.Set(k, v)
			}
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if !statuses[rr.Code] {
			t.Fatalf("status %d is not one the documentation lists", rr.Code)
		}
		if ct := rr.Header().Get("Content-Type"); !types[ct] {
			t.Fatalf("Content-Type %q", ct)
		}
		for k, vs := range rr.Header() {
			for _, v := range vs {
				if strings.ContainsAny(v, "\r\n") {
					t.Fatalf("header %s has a line break: %q", k, v)
				}
			}
		}
		if rr.Header().Get("Content-Type") == ctHTML {
			// Our own pages hold no script, so one in the page came from the
			// client, and what the client sent may appear only escaped.
			if body := rr.Body.String(); strings.Contains(strings.ToLower(body), "<script") {
				t.Fatalf("a client's <script reached the HTML unescaped: %q", body)
			}
		}
		if method == "HEAD" && rr.Body.Len() != 0 {
			t.Fatalf("a HEAD answer has a body of %d bytes", rr.Body.Len())
		}
	})
}
