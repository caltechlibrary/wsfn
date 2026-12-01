package wsfn

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// makeCertificate returns a self-signed certificate and its key, in PEM, for
// 127.0.0.1 and localhost, with a serial number that tells it from another.
func makeCertificate(t *testing.T) (certPEM, keyPEM []byte, serial *big.Int) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, err = rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, DNSNames: []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return certPEM, keyPEM, serial
}

// writePair writes a certificate and key, and moves their modification times
// to when, so a change is seen even by a file system with coarse time stamps.
func writePair(t *testing.T, certPath, keyPath string, certPEM, keyPEM []byte, when time.Time) {
	t.Helper()
	for path, body := range map[string][]byte{certPath: certPEM, keyPath: keyPEM} {
		if err := os.WriteFile(path, body, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
}

// runTLS starts an https service on a free port with the given files and
// returns its address once it answers.
func runTLS(t *testing.T, certPath, keyPath string) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("cannot listen:", err)
	}
	_, port, _ := net.SplitHostPort(l.Addr().String())
	l.Close()
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "index.html"), []byte("hi"), 0o644)
	ws := &WebService{DocRoot: root, Https: &Service{Scheme: "https", Host: "127.0.0.1", Port: port, CertPEM: certPath, KeyPEM: keyPath}}
	go ws.Run()
	addr := "127.0.0.1:" + port
	for i := 0; i < 60; i++ {
		if conn, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true}); err == nil {
			conn.Close()
			return addr
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the https service did not start")
	return ""
}

// servedSerial returns the serial number of the certificate the service
// presents now.
func servedSerial(t *testing.T, addr string) *big.Int {
	t.Helper()
	conn, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	return conn.ConnectionState().PeerCertificates[0].SerialNumber
}

// TestCertificateIsReloaded checks a renewed certificate is served without a
// restart. certbot renews about every 60 days and the service loaded the
// certificate once, so it went on presenting the old one until it was restarted.
func TestCertificateIsReloaded(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	cert1, key1, serial1 := makeCertificate(t)
	writePair(t, certPath, keyPath, cert1, key1, time.Now().Add(-2*time.Hour))
	addr := runTLS(t, certPath, keyPath)
	if got := servedSerial(t, addr); got.Cmp(serial1) != 0 {
		t.Fatalf("expected the first certificate, got serial %v want %v", got, serial1)
	}
	cert2, key2, serial2 := makeCertificate(t)
	writePair(t, certPath, keyPath, cert2, key2, time.Now())
	if got := servedSerial(t, addr); got.Cmp(serial2) != 0 {
		t.Errorf("expected the renewed certificate without a restart, got serial %v want %v", got, serial2)
	}
	if got := servedSerial(t, addr); got.Cmp(serial2) != 0 {
		t.Errorf("expected the renewed certificate to go on being served, got serial %v", got)
	}
}

// TestCertificateReloadSurvivesAPartialRenewal checks a renewal caught half
// way (the new certificate written, its key not yet, or a file cut short) does
// not stop the service or change what it presents, and the complete pair is
// picked up when it arrives.
func TestCertificateReloadSurvivesAPartialRenewal(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	cert1, key1, serial1 := makeCertificate(t)
	writePair(t, certPath, keyPath, cert1, key1, time.Now().Add(-3*time.Hour))
	addr := runTLS(t, certPath, keyPath)

	cert2, key2, serial2 := makeCertificate(t)
	// The new certificate with the old key: the pair does not match.
	writePair(t, certPath, keyPath, cert2, key1, time.Now().Add(-2*time.Hour))
	if got := servedSerial(t, addr); got.Cmp(serial1) != 0 {
		t.Errorf("expected the certificate in use to go on being served for a mismatched pair, got %v", got)
	}
	// A key cut short.
	writePair(t, certPath, keyPath, cert2, key2[:len(key2)/2], time.Now().Add(-time.Hour))
	if got := servedSerial(t, addr); got.Cmp(serial1) != 0 {
		t.Errorf("expected the certificate in use to go on being served for a truncated key, got %v", got)
	}
	// The complete pair.
	writePair(t, certPath, keyPath, cert2, key2, time.Now())
	if got := servedSerial(t, addr); got.Cmp(serial2) != 0 {
		t.Errorf("expected the complete pair to be picked up, got %v want %v", got, serial2)
	}
}

// TestCertificateReloadFollowsCertbotLinks checks the layout certbot makes:
// live/fullchain.pem and live/privkey.pem are links into archive/, and a
// renewal writes new files there and repoints the links.
func TestCertificateReloadFollowsCertbotLinks(t *testing.T) {
	dir := t.TempDir()
	archive, live := filepath.Join(dir, "archive"), filepath.Join(dir, "live")
	os.MkdirAll(archive, 0o700)
	os.MkdirAll(live, 0o700)
	cert1, key1, serial1 := makeCertificate(t)
	cert2, key2, serial2 := makeCertificate(t)
	writePair(t, filepath.Join(archive, "fullchain1.pem"), filepath.Join(archive, "privkey1.pem"), cert1, key1, time.Now().Add(-2*time.Hour))
	writePair(t, filepath.Join(archive, "fullchain2.pem"), filepath.Join(archive, "privkey2.pem"), cert2, key2, time.Now().Add(-time.Hour))
	link := func(n string) {
		for _, name := range []string{"fullchain", "privkey"} {
			p := filepath.Join(live, name+".pem")
			os.Remove(p)
			if err := os.Symlink(filepath.Join("..", "archive", name+n+".pem"), p); err != nil {
				t.Skip("cannot make symbolic links:", err)
			}
		}
	}
	link("1")
	addr := runTLS(t, filepath.Join(live, "fullchain.pem"), filepath.Join(live, "privkey.pem"))
	if got := servedSerial(t, addr); got.Cmp(serial1) != 0 {
		t.Fatalf("expected the first certificate, got %v", got)
	}
	link("2")
	if got := servedSerial(t, addr); got.Cmp(serial2) != 0 {
		t.Errorf("expected the certificate the repointed links name, got %v want %v", got, serial2)
	}
}

// TestACMEChallengeIsServed checks certbot --webroot can reach its token file
// through the service: a token file at the top of /.well-known/acme-challenge/
// is served, and nothing else under .well-known is.
func TestACMEChallengeIsServed(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		".well-known/acme-challenge/LoqXcYV8q5ONbJQxbmR7SCTNo3tiAXDfowyjxAjEuX0": "token.key",
		".well-known/acme-challenge/not.a.token":                                  "no",
		".well-known/secret.txt":                                                  "no",
		"index.html": "hi",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	base := runServer(t, &WebService{DocRoot: root})
	tests := map[string]int{
		"/.well-known/acme-challenge/LoqXcYV8q5ONbJQxbmR7SCTNo3tiAXDfowyjxAjEuX0": 200,
		"/.well-known/acme-challenge/not.a.token":                                  403,
		"/.well-known/acme-challenge/":                                             403,
		"/.well-known/secret.txt":                                                  403,
		"/.well-known/acme-challenge/missing":                                      404,
	}
	for target, want := range tests {
		resp, err := http.Get(base + target)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("%s: expected %d, got %d", target, want, resp.StatusCode)
		}
	}
}
