package receptionbotweb

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.viam.com/rdk/logging"
)

func TestServeTLS(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cached_cloud_config_part.json")
	certPEM := writeCachedConfig(t, path, "first")
	certs, err := newCertLoader(path, logging.NewTestLogger(t))
	if err != nil {
		t.Fatal(err)
	}

	port := freePort(t)
	web := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})}
	if err := serve(web, port, certs, logging.NewTestLogger(t)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = web.Close() })

	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(certPEM)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	resp, err := client.Get(fmt.Sprintf("https://127.0.0.1:%d/", port))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.TLS == nil {
		t.Fatalf("got status %d, tls %v", resp.StatusCode, resp.TLS != nil)
	}
}

func TestCertLoaderReloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cached_cloud_config_part.json")
	writeCachedConfig(t, path, "first")
	certs, err := newCertLoader(path, logging.NewTestLogger(t))
	if err != nil {
		t.Fatal(err)
	}

	// A renewal rewrites the file; the new cert should be served.
	writeCachedConfig(t, path, "second")
	bumpModTime(t, path, time.Minute)
	if got := servedCN(t, certs); got != "second" {
		t.Fatalf("after renewal got %q, want second", got)
	}

	// A broken rewrite keeps the last good cert.
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	bumpModTime(t, path, 2*time.Minute)
	if got := servedCN(t, certs); got != "second" {
		t.Fatalf("after bad rewrite got %q, want second", got)
	}
}

func TestCertLoaderUnavailable(t *testing.T) {
	dir := t.TempDir()
	if _, err := newCertLoader(filepath.Join(dir, "missing.json"), logging.NewTestLogger(t)); err == nil {
		t.Error("expected an error for a missing cache file")
	}

	noCert := filepath.Join(dir, "no_cert.json")
	if err := os.WriteFile(noCert, []byte(`{"cloud":{"id":"part"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := newCertLoader(noCert, logging.NewTestLogger(t)); err == nil {
		t.Error("expected an error for a cache file without a cert")
	}
}

func TestMachineCertFallsBack(t *testing.T) {
	t.Setenv("VIAM_MACHINE_PART_ID", "")
	if machineCert(logging.NewTestLogger(t)) != nil {
		t.Error("expected nil (plain HTTP) without a part ID")
	}
}

func servedCN(t *testing.T, certs *certLoader) string {
	t.Helper()
	cert, err := certs.GetCertificate(nil)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	return leaf.Subject.CommonName
}

func bumpModTime(t *testing.T, path string, by time.Duration) {
	t.Helper()
	ts := time.Now().Add(by)
	if err := os.Chtimes(path, ts, ts); err != nil {
		t.Fatal(err)
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	// The port is only free for reuse once the listener is closed.
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

// writeCachedConfig writes a viam-server-style cached cloud config holding a fresh self-signed cert
// for 127.0.0.1 with the given common name, and returns the cert PEM.
func writeCachedConfig(t *testing.T, path, cn string) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	cfg := map[string]any{"cloud": map[string]any{
		"id":              "part",
		"tls_certificate": string(certPEM),
		"tls_private_key": string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})),
	}}
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return certPEM
}
