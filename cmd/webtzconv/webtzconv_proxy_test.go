// webtzconv_proxy_test.go - end-to-end tests: a real webtzconv behind a real
// wsfn WebService reverse proxy, on free ports. They prove the proxy options
// (wsfn/DR-0021) with a real backend: front-end path changes, the Host check,
// exact routes beside static files, Accept negotiation, header handling.
// Written first and run RED. See agents/projects/wsfn/plans/webtzconv.md.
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
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caltechlibrary/wsfn"
)

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("cannot listen:", err)
	}
	_, port, _ := net.SplitHostPort(l.Addr().String())
	l.Close()
	return port
}

// waitFor polls until url answers (any status) or the service did not start.
func waitFor(t *testing.T, ws *wsfn.WebService, url string, hdr map[string]string) {
	t.Helper()
	for i := 0; i < 80; i++ {
		req, _ := http.NewRequest("GET", url, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		if resp, err := http.DefaultClient.Do(req); err == nil {
			resp.Body.Close()
			t.Cleanup(func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				ws.Shutdown(ctx)
			})
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s did not start", url)
}

// startBackend runs the real webtzconv service (what main runs, on a free
// port) and returns its base URL, "http://127.0.0.1:PORT".
func startBackend(t *testing.T) string {
	t.Helper()
	port := freePort(t)
	ws, err := newService("127.0.0.1", port)
	if err != nil || ws == nil {
		t.Fatalf("newService: %v", err)
	}
	go ws.Run()
	base := "http://127.0.0.1:" + port
	waitFor(t, ws, base+"/", nil)
	return base
}

// route is one reverse proxy route of a front end.
type route struct {
	prefix string
	opts   wsfn.ReverseProxyOptions
}

// startFront runs a webserver-like front end with static files and the
// routes, and returns its base URL.
func startFront(t *testing.T, backend string, routes ...route) string {
	t.Helper()
	docroot := t.TempDir()
	for name, body := range map[string]string{"index.html": "<h1>static home</h1>\n", "about.html": "<h1>static about</h1>\n"} {
		if err := os.WriteFile(filepath.Join(docroot, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rps := wsfn.NewReverseProxyService()
	for _, r := range routes {
		r.opts.URL = backend
		if err := rps.AddReverseProxyRouteOptions(r.prefix, r.opts); err != nil {
			t.Fatalf("route %s: %v", r.prefix, err)
		}
	}
	port := freePort(t)
	ws := &wsfn.WebService{
		DocRoot:      docroot,
		ReverseProxy: rps,
		Http:         &wsfn.Service{Scheme: "http", Host: "127.0.0.1", Port: port},
	}
	go ws.Run()
	base := "http://127.0.0.1:" + port
	waitFor(t, ws, base+"/index.html", nil)
	return base
}

// fetch asks the front end for path as a client that used the Host given
// (empty is the front end's own address).
func fetch(t *testing.T, base, path, host string, hdr map[string]string) (int, http.Header, string) {
	t.Helper()
	req, err := http.NewRequest("GET", base+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		req.Host = host
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(body)
}

func fromBackend(h http.Header) bool {
	return strings.HasPrefix(h.Get("Server"), "webtzconv/")
}

var (
	backendHostOpts = wsfn.ReverseProxyOptions{Host: wsfn.HostBackend}
	jsonAccept      = map[string]string{"Accept": typeJSON}
)

const wantLondon = "2026-12-09T17:00:00Z"

func londonFrom(t *testing.T, body string) {
	t.Helper()
	var c conversion
	if err := json.Unmarshal([]byte(body), &c); err != nil {
		t.Fatalf("not a conversion: %v, %q", err, body)
	}
	if len(c.To) != 1 || c.To[0].Time != wantLondon {
		t.Errorf("to = %+v, want London at %s", c.To, wantLondon)
	}
}

// With the default host option the proxy sends the client's Host, and the
// service, which answers only its own, refuses it. This is the problem
// host = "backend" exists for.
func TestProxyDefaultHostIsRefusedByTheService(t *testing.T) {
	backend := startBackend(t)
	front := startFront(t, backend, route{prefix: "/tz/"})
	status, h, body := fetch(t, front, "/tz/convert.json?"+q1, "front.example.org", nil)
	if status != 421 || !fromBackend(h) {
		t.Errorf("status %d (from the service: %v), want the service's 421; body %q", status, fromBackend(h), body)
	}
}

func TestProxyHostBackendUnderPrefixes(t *testing.T) {
	backend := startBackend(t)
	front := startFront(t, backend,
		route{prefix: "/tz/", opts: backendHostOpts},
		route{prefix: "/api/v1/tz/", opts: backendHostOpts},
	)
	for _, prefix := range []string{"/tz", "/api/v1/tz"} {
		status, h, body := fetch(t, front, prefix+"/convert.json?"+q1, "front.example.org", nil)
		if status != 200 || !fromBackend(h) {
			t.Fatalf("%s: status %d (from the service: %v), body %q", prefix, status, fromBackend(h), body)
		}
		londonFrom(t, body)
	}
	// The prefix alone is the service's index page, and the Link headers it
	// sends are relative, so they resolve under the prefix.
	status, h, body := fetch(t, front, "/tz/", "front.example.org", jsonAccept)
	if status != 200 || !fromBackend(h) || !strings.Contains(body, `"base_url":"http://front.example.org"`) {
		t.Errorf("/tz/: status %d (from the service: %v), body %q", status, fromBackend(h), body)
	}
	if _, h, _ := fetch(t, front, "/tz/convert?"+q1, "front.example.org", nil); !strings.Contains(strings.Join(h.Values("Link"), ","), "<convert.json?") {
		t.Errorf("the Link headers are not relative: %q", h.Values("Link"))
	}
	// The static file is not the service's.
	if status, h, _ := fetch(t, front, "/index.html", "front.example.org", nil); status != 200 || fromBackend(h) {
		t.Errorf("/index.html: status %d, from the service %v", status, fromBackend(h))
	}
}

func TestProxyKeepPrefixSendsThePathUnchanged(t *testing.T) {
	backend := startBackend(t)
	front := startFront(t, backend, route{prefix: "/tz/", opts: wsfn.ReverseProxyOptions{Host: wsfn.HostBackend, KeepPrefix: true}})
	status, h, _ := fetch(t, front, "/tz/convert.json?"+q1, "front.example.org", jsonAccept)
	if status != 404 || !fromBackend(h) {
		t.Errorf("status %d (from the service: %v), want the service's 404 for /tz/convert.json", status, fromBackend(h))
	}
}

// The service at the root of the site, beside static files: exact routes.
func rootRoutes() []route {
	exact := wsfn.ReverseProxyOptions{Host: wsfn.HostBackend, Match: wsfn.MatchExact, KeepPrefix: true}
	withSuffixes := exact
	withSuffixes.Suffixes = []string{".json", ".html", ".md"}
	return []route{{prefix: "/convert", opts: withSuffixes}, {prefix: "/", opts: exact}}
}

func TestProxyExactRoutesBesideStaticFiles(t *testing.T) {
	backend := startBackend(t)
	front := startFront(t, backend, rootRoutes()...)
	for _, p := range []string{"/convert.json?" + q1, "/convert?" + q1, "/convert.md?" + q1, "/convert.html?" + q1} {
		status, h, body := fetch(t, front, p, "front.example.org", jsonAccept)
		if status != 200 || !fromBackend(h) || !strings.Contains(body, "17:00:00") {
			t.Errorf("%s: status %d (from the service: %v), body %q", p, status, fromBackend(h), body)
		}
	}
	// "/" is the service's index. The static home page cannot be asked for as
	// /index.html: the file server redirects that to "/", which is now the
	// service's, so another static file shows the front end still serves files.
	if status, h, _ := fetch(t, front, "/", "front.example.org", jsonAccept); status != 200 || !fromBackend(h) {
		t.Errorf("/: status %d, from the service %v", status, fromBackend(h))
	}
	if status, h, body := fetch(t, front, "/about.html", "front.example.org", nil); status != 200 || fromBackend(h) || !strings.Contains(body, "static about") {
		t.Errorf("/about.html: status %d, from the service %v, body %q", status, fromBackend(h), body)
	}
	// Paths that are not listed do not reach the service, even ones it knows.
	for _, p := range []string{"/convert/", "/convert.xml", "/nope", "/convertx"} {
		status, h, _ := fetch(t, front, p, "front.example.org", jsonAccept)
		if fromBackend(h) {
			t.Errorf("%s reached the service (status %d) but is not a listed path", p, status)
		}
		if status != 404 {
			t.Errorf("%s: status %d, want the front end's 404", p, status)
		}
	}
}

func TestProxyPassesNegotiation(t *testing.T) {
	backend := startBackend(t)
	front := startFront(t, backend, rootRoutes()...)
	tests := []struct{ accept, ct string }{
		{"", ctMD},
		{typeMD, ctMD},
		{typeHTML, ctHTML},
		{typeJSON, ctJSON},
		{"text/html;q=0.1, application/json", ctJSON},
	}
	for _, tt := range tests {
		hdr := map[string]string{}
		if tt.accept != "" {
			hdr["Accept"] = tt.accept
		}
		status, h, _ := fetch(t, front, "/convert?"+q1, "front.example.org", hdr)
		if status != 200 || h.Get("Content-Type") != tt.ct {
			t.Errorf("Accept %q: status %d type %q, want %q", tt.accept, status, h.Get("Content-Type"), tt.ct)
		}
		if h.Get("Vary") != "Accept" || !strings.Contains(strings.Join(h.Values("Link"), ", "), `rel="alternate"`) {
			t.Errorf("Accept %q: Vary %q, Link %q did not pass through the proxy", tt.accept, h.Get("Vary"), h.Values("Link"))
		}
	}
	if status, _, _ := fetch(t, front, "/convert?"+q1, "front.example.org", map[string]string{"Accept": "image/png"}); status != 406 {
		t.Errorf("image/png: status %d, want the service's 406", status)
	}
}

func TestProxyForwardedHeaders(t *testing.T) {
	backend := startBackend(t)
	front := startFront(t, backend, rootRoutes()...)
	base := func(hdr map[string]string) string {
		hdr["Accept"] = typeJSON
		status, _, body := fetch(t, front, "/", "front.example.org", hdr)
		if status != 200 {
			t.Fatalf("/: status %d, body %q", status, body)
		}
		var v struct {
			BaseURL string `json:"base_url"`
		}
		if err := json.Unmarshal([]byte(body), &v); err != nil {
			t.Fatalf("%v, %q", err, body)
		}
		return v.BaseURL
	}
	// The client's Host and the front end's scheme reach the service in the
	// forwarded headers.
	if got := base(map[string]string{}); got != "http://front.example.org" {
		t.Errorf("base_url = %q, want http://front.example.org", got)
	}
	// A client's own forwarded headers are discarded, so it cannot make the
	// service build links for another host or scheme.
	got := base(map[string]string{"X-Forwarded-Host": "evil.example.org", "X-Forwarded-Proto": "https"})
	if got != "http://front.example.org" {
		t.Errorf("base_url = %q: a client supplied X-Forwarded-* reached the service", got)
	}
}
