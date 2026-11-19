package receptionbotweb

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"go.viam.com/rdk/logging"
	rutils "go.viam.com/rdk/utils"
)

// The machine's TLS certificate (a Let's Encrypt wildcard for *.<location>.viam.cloud, whose DNS
// points at the machine's LAN addresses) isn't exposed to modules, but viam-server caches its cloud
// config, cert included, at $VIAM_HOME/cached_cloud_config_<part id>.json. We read it from there.
// That file is a viam-server implementation detail, so any failure falls back to plain HTTP.

func cachedCloudConfigPath(partID string) string {
	return filepath.Join(rutils.ViamDotDir, fmt.Sprintf("cached_cloud_config_%s.json", partID))
}

// certLoader serves the certificate from the cached cloud config, re-reading it when the file changes
// so renewals (every ~45 days) are picked up without restarting.
type certLoader struct {
	path   string
	logger logging.Logger

	mu      sync.Mutex
	modTime time.Time
	cert    *tls.Certificate
}

func newCertLoader(path string, logger logging.Logger) (*certLoader, error) {
	c := &certLoader{path: path, logger: logger}
	if _, err := c.GetCertificate(nil); err != nil {
		return nil, err
	}
	return c, nil
}

// GetCertificate implements tls.Config.GetCertificate. If a changed file can't be read, it keeps
// serving the previous certificate rather than failing handshakes.
func (c *certLoader) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	info, err := os.Stat(c.path)
	if err == nil && c.cert != nil && info.ModTime().Equal(c.modTime) {
		return c.cert, nil
	}
	if err == nil {
		var cert tls.Certificate
		if cert, err = loadCachedCert(c.path); err == nil {
			c.cert, c.modTime = &cert, info.ModTime()
			return c.cert, nil
		}
	}
	if c.cert == nil {
		return nil, err
	}
	c.logger.Warnw("couldn't reload the machine's TLS certificate; keeping the previous one", "error", err)
	if info != nil {
		c.modTime = info.ModTime() // don't retry on every handshake until the file changes again
	}
	return c.cert, nil
}

func loadCachedCert(path string) (tls.Certificate, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return tls.Certificate{}, err
	}
	var cfg struct {
		Cloud struct {
			TLSCertificate string `json:"tls_certificate"`
			TLSPrivateKey  string `json:"tls_private_key"`
		} `json:"cloud"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return tls.Certificate{}, fmt.Errorf("parsing %s: %w", path, err)
	}
	if cfg.Cloud.TLSCertificate == "" || cfg.Cloud.TLSPrivateKey == "" {
		return tls.Certificate{}, errors.New(path + " has no TLS certificate")
	}
	cert, err := tls.X509KeyPair([]byte(cfg.Cloud.TLSCertificate), []byte(cfg.Cloud.TLSPrivateKey))
	if err != nil {
		return tls.Certificate{}, err
	}
	// X509KeyPair fills in Leaf (Go 1.23+).
	if cert.Leaf != nil && time.Now().After(cert.Leaf.NotAfter) {
		return tls.Certificate{}, fmt.Errorf("certificate in %s expired at %v", path, cert.Leaf.NotAfter)
	}
	return cert, nil
}
