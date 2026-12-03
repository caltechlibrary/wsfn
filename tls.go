package wsfn

import (
	"crypto/tls"
	"log"
	"net/http"
	"os"
	"sync"
)

// fileStamp identifies the state of a certificate and key pair: the modification
// time and size of each file, as the operating system reports them for what the
// path points at now. certbot keeps its files in archive/ and makes the paths
// in live/ links to them; a renewal writes new files and repoints the links,
// so following the links is what shows a change.
type fileStamp struct {
	certMod, keyMod   int64
	certSize, keySize int64
}

// certReloader presents the certificate in a pair of files and picks up a
// renewed one without a restart. A service that loads its certificate once
// goes on presenting the old one after certbot renews it, about every 60
// days, until the program is restarted.
type certReloader struct {
	certPEM, keyPEM string

	mu     sync.Mutex
	cert   *tls.Certificate
	stamp  fileStamp
	failed fileStamp
}

// stampOf reads the state of the two files.
func (r *certReloader) stampOf() (fileStamp, error) {
	var s fileStamp
	c, err := os.Stat(r.certPEM)
	if err != nil {
		return s, err
	}
	k, err := os.Stat(r.keyPEM)
	if err != nil {
		return s, err
	}
	s.certMod, s.certSize = c.ModTime().UnixNano(), c.Size()
	s.keyMod, s.keySize = k.ModTime().UnixNano(), k.Size()
	return s, nil
}

// newCertReloader loads a certificate and key and returns a reloader for them,
// or the error from loading them.
//
// @param certPEM {string} path to the certificate (fullchain.pem for certbot)
// @param keyPEM {string} path to the private key (privkey.pem for certbot)
// @returns {*certReloader} the reloader, whose GetCertificate goes in a tls.Config
// @returns {error} an error from reading the files, or from them not being a pair
// @example
//
//	r, err := newCertReloader("fullchain.pem", "privkey.pem")
//	config := &tls.Config{GetCertificate: r.GetCertificate}
func newCertReloader(certPEM, keyPEM string) (*certReloader, error) {
	r := &certReloader{certPEM: certPEM, keyPEM: keyPEM}
	stamp, err := r.stampOf()
	if err != nil {
		return nil, err
	}
	cert, err := tls.LoadX509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	r.cert, r.stamp = &cert, stamp
	return r, nil
}

// GetCertificate is a tls.Config's GetCertificate: it returns the certificate
// in use, first loading the files again if either has changed since the last
// time. A pair that cannot be loaded (a renewal caught half way, the new
// certificate written and its key not yet, or a file cut short) leaves the
// certificate in use as it is, is logged once, and is tried again when the
// files change again. The check is two stat calls per handshake.
//
// @param hello {*tls.ClientHelloInfo} the client's hello, not used
// @returns {*tls.Certificate} the certificate to present
// @returns {error} always nil: there is always a certificate in use
func (r *certReloader) GetCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	stamp, err := r.stampOf()
	if err != nil || stamp == r.stamp || stamp == r.failed {
		// Unchanged, or a file is missing for the moment (a renewal replacing
		// a link): keep what is in use.
		return r.cert, nil
	}
	cert, err := tls.LoadX509KeyPair(r.certPEM, r.keyPEM)
	if err != nil {
		r.failed = stamp
		log.Printf("tls: %s and %s changed but cannot be loaded, so the certificate in use stays: %s", r.certPEM, r.keyPEM, err)
		return r.cert, nil
	}
	r.cert, r.stamp = &cert, stamp
	log.Printf("tls: loaded the certificate in %s", r.certPEM)
	return r.cert, nil
}

// newTLSServer builds the https server for a service, presenting the
// certificate in its files and picking up a renewed one without a restart. The
// caller runs it with ListenAndServeTLS("", "") and keeps it for Shutdown.
//
// @param s {*Service} the https service: its address, CertPEM and KeyPEM
// @param handler {http.Handler} what to serve
// @returns {*http.Server, error} the server, or an error that classifies as the exit codes do: 66 for a missing file, 78 for files that are not a pair
// @example
//
//	server, err := newTLSServer(ws.Https, handler)
func newTLSServer(s *Service, handler http.Handler) (*http.Server, error) {
	r, err := newCertReloader(s.CertPEM, s.KeyPEM)
	if err != nil {
		return nil, classifyLoad(err)
	}
	return &http.Server{
		Addr:      s.Hostname(),
		Handler:   handler,
		TLSConfig: &tls.Config{GetCertificate: r.GetCertificate, MinVersion: tls.VersionTLS12},
	}, nil
}
