package wsfn

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// freeAddress returns a host and a port nothing is listening on.
func freeAddress(t *testing.T) (string, string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("cannot listen:", err)
	}
	defer l.Close()
	host, port, _ := net.SplitHostPort(l.Addr().String())
	return host, port
}

// waitFor polls until the URL answers.
func waitFor(t *testing.T, url string) {
	t.Helper()
	for i := 0; i < 60; i++ {
		if resp, err := http.Get(url); err == nil {
			resp.Body.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("server did not start: " + url)
}

// TestShutdownStopsRun checks an embedding program can stop the service. Run
// used http.ListenAndServe, which keeps no handle on the server, so the only
// way to stop was to end the process, and a program such as datasetd that
// closes its collections on SIGTERM had no way to stop listening first.
// Run returns nil after a Shutdown, as the standard library's server returns
// http.ErrServerClosed and a caller should not have to know that.
func TestShutdownStopsRun(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "index.html"), []byte("hi"), 0o644)
	host, port := freeAddress(t)
	ws := &WebService{DocRoot: root, Http: &Service{Scheme: "http", Host: host, Port: port}}
	done := make(chan error, 1)
	go func() { done <- ws.Run() }()
	waitFor(t, "http://"+host+":"+port+"/index.html")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := ws.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("expected Run to return nil after Shutdown, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after Shutdown")
	}
	if resp, err := http.Get("http://" + host + ":" + port + "/index.html"); err == nil {
		resp.Body.Close()
		t.Error("expected the port to be closed after Shutdown")
	}
}

// TestShutdownWaitsForARequestInFlight checks a request being answered when
// Shutdown is called is finished, not cut off: that is what makes it graceful.
func TestShutdownWaitsForARequestInFlight(t *testing.T) {
	host, port := freeAddress(t)
	started := make(chan struct{})
	release := make(chan struct{})
	ws := &WebService{
		NoStatic: true,
		Http:     &Service{Scheme: "http", Host: host, Port: port},
		Mounts: map[string]Mount{"/slow/": {Handler: http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
			close(started)
			<-release
			res.Write([]byte("finished"))
		})}},
	}
	done := make(chan error, 1)
	go func() { done <- ws.Run() }()
	waitFor(t, "http://"+host+":"+port+"/nothing")

	var status atomic.Int32
	got := make(chan struct{})
	go func() {
		defer close(got)
		if resp, err := http.Get("http://" + host + ":" + port + "/slow/"); err == nil {
			status.Store(int32(resp.StatusCode))
			resp.Body.Close()
		}
	}()
	<-started
	shut := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		shut <- ws.Shutdown(ctx)
	}()
	select {
	case <-shut:
		t.Fatal("Shutdown returned while a request was still being answered")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	if err := <-shut; err != nil {
		t.Errorf("Shutdown: %v", err)
	}
	<-got
	if status.Load() != http.StatusOK {
		t.Errorf("expected the request in flight to finish with 200, got %d", status.Load())
	}
	if err := <-done; err != nil {
		t.Errorf("expected Run to return nil, got %v", err)
	}
}

// TestShutdownBeforeRun checks a Shutdown that arrives before the listener is
// up (a signal during start-up) is not lost: Run returns without serving.
func TestShutdownBeforeRun(t *testing.T) {
	host, port := freeAddress(t)
	ws := &WebService{NoStatic: true, Http: &Service{Scheme: "http", Host: host, Port: port}}
	if err := ws.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown before Run: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- ws.Run() }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("expected nil, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run kept serving after an earlier Shutdown")
	}
}

// TestShutdownStopsBothServices checks http and https stop together.
func TestShutdownStopsBothServices(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	cert, key, _ := makeCertificate(t)
	writePair(t, certPath, keyPath, cert, key, time.Now())
	hHost, hPort := freeAddress(t)
	sHost, sPort := freeAddress(t)
	ws := &WebService{
		NoStatic: true,
		Http:     &Service{Scheme: "http", Host: hHost, Port: hPort},
		Https:    &Service{Scheme: "https", Host: sHost, Port: sPort, CertPEM: certPath, KeyPEM: keyPath},
	}
	done := make(chan error, 1)
	go func() { done <- ws.Run() }()
	waitFor(t, "http://"+hHost+":"+hPort+"/x")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := ws.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if err := <-done; err != nil {
		t.Errorf("expected Run to return nil, got %v", err)
	}
	for _, addr := range []string{hHost + ":" + hPort, sHost + ":" + sPort} {
		if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			c.Close()
			t.Errorf("expected %s to be closed", addr)
		}
	}
}
