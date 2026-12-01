package wsfn

import (
	"strings"
	"testing"
)

// TestServiceHostnameDefaults checks the address a service listens on. The
// documentation has always said the host defaults to localhost and the port to
// 8000 (8443 for https); the code joined whatever was set, so a port with no
// host listened on every interface and a host with no port could not listen.
func TestServiceHostnameDefaults(t *testing.T) {
	tests := []struct {
		name    string
		service Service
		want    string
	}{
		{"http, nothing set", Service{Scheme: "http"}, "localhost:8000"},
		{"no scheme, nothing set", Service{}, "localhost:8000"},
		{"https, nothing set", Service{Scheme: "https"}, "localhost:8443"},
		{"https in capitals", Service{Scheme: "HTTPS"}, "localhost:8443"},
		{"host only", Service{Scheme: "http", Host: "127.0.0.1"}, "127.0.0.1:8000"},
		{"host only, https", Service{Scheme: "https", Host: "example.org"}, "example.org:8443"},
		{"port only is localhost, not every interface", Service{Scheme: "http", Port: "9000"}, "localhost:9000"},
		{"both", Service{Scheme: "http", Host: "example.org", Port: "9000"}, "example.org:9000"},
		{"every interface, written out", Service{Scheme: "http", Host: "0.0.0.0", Port: "80"}, "0.0.0.0:80"},
		{"an IPv6 address", Service{Scheme: "http", Host: "::1", Port: "8000"}, "[::1]:8000"},
		{"an IPv6 address in brackets", Service{Scheme: "http", Host: "[::1]", Port: "8000"}, "[::1]:8000"},
		{"any free port", Service{Scheme: "http", Host: "127.0.0.1", Port: "0"}, "127.0.0.1:0"},
	}
	for _, tt := range tests {
		if got := tt.service.Hostname(); got != tt.want {
			t.Errorf("%s: expected %q, got %q", tt.name, tt.want, got)
		}
	}
	if got := (&Service{Scheme: "https", Host: "example.org"}).String(); got != "https://example.org:8443" {
		t.Errorf("expected String to show the defaults, got %q", got)
	}
}

// TestServiceValidate checks a service that cannot listen is a configuration
// error (exit 78) found when the configuration loads, and not "missing port in
// address" from the listener (which was exit 69, a service that cannot be
// reached).
func TestServiceValidate(t *testing.T) {
	good := []*Service{nil, {}, {Scheme: "http", Port: "8000"}, {Scheme: "https", Host: "example.org", Port: "443"}, {Port: "0"}, {Host: "::1"}, {Port: "65535"}}
	for _, s := range good {
		if err := s.Validate(); err != nil {
			t.Errorf("%+v: expected it to be valid, got %v", s, err)
		}
	}
	bad := []struct {
		name    string
		service Service
	}{
		{"a port that is not a number", Service{Port: "http"}},
		{"a port that is too large", Service{Port: "65536"}},
		{"a negative port", Service{Port: "-1"}},
		{"a port with a space", Service{Port: "80 80"}},
		{"a host with a space", Service{Host: "my host"}},
		{"a host with a slash", Service{Host: "example.org/x"}},
		{"a host with a line break", Service{Host: "a\r\nb"}},
		{"another scheme", Service{Scheme: "ftp"}},
	}
	for _, tt := range bad {
		err := tt.service.Validate()
		if err == nil || ExitCode(err) != 78 {
			t.Errorf("%s: expected a configuration error (78), got %v", tt.name, err)
		}
	}
}

// TestServicesLoadWithConfiguration checks a bad [http] or [https] stops the
// load, naming the file, and that an incomplete one loads and takes the
// defaults.
func TestServicesLoadWithConfiguration(t *testing.T) {
	dir := t.TempDir()
	portOnly := writeTemp(t, dir, "ok.toml", "htdocs = \""+dir+"\"\n[http]\nport = \"9000\"\n")
	ws, err := LoadWebService(portOnly)
	if err != nil || ws.Http.Hostname() != "localhost:9000" {
		t.Errorf("expected a port with no host to load as localhost:9000, got %v (%v)", ws.Http, err)
	}
	bad := writeTemp(t, dir, "bad.toml", "htdocs = \""+dir+"\"\n[http]\nport = \"notaport\"\n")
	if _, err := LoadWebService(bad); err == nil || ExitCode(err) != 78 || !strings.Contains(err.Error(), "bad.toml") {
		t.Errorf("expected a configuration error naming the file, got %v", err)
	}
	badHTTPS := writeTemp(t, dir, "badhttps.toml", "htdocs = \""+dir+"\"\n[https]\nhost = \"a b\"\ncert_pem = \"c\"\nkey_pem = \"k\"\n")
	if _, err := LoadWebService(badHTTPS); err == nil || ExitCode(err) != 78 {
		t.Errorf("expected a bad https host to be a configuration error, got %v", err)
	}
}

// TestRunRefusesBadService checks Run will not start with a service that
// cannot listen, for a service built in code.
func TestRunRefusesBadService(t *testing.T) {
	ws := &WebService{DocRoot: t.TempDir(), Http: &Service{Scheme: "http", Host: "127.0.0.1", Port: "notaport"}}
	if got := runOrTimeout(t, ws); got != 78 {
		t.Errorf("expected 78, got %d", got)
	}
}
