package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"log"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// certStore отдаёт TLS-сертификат из stateDir/cert.pem и key.pem и
// перечитывает их, когда файлы меняются (например, после продления
// certbot). Перезапуск не нужен, поэтому сессии входа не теряются.
type certStore struct {
	certFile, keyFile string

	mu      sync.Mutex
	cert    *tls.Certificate
	mod     time.Time
	checked time.Time
}

// newCertStore загружает сертификат; если его нет, создаёт самоподписанный.
func newCertStore(stateDir, hosts string) (*certStore, error) {
	s := &certStore{
		certFile: filepath.Join(stateDir, "cert.pem"),
		keyFile:  filepath.Join(stateDir, "key.pem"),
	}
	if _, err := tls.LoadX509KeyPair(s.certFile, s.keyFile); err != nil {
		if err := createSelfSigned(stateDir, s.certFile, s.keyFile, hosts); err != nil {
			return nil, err
		}
	}
	if err := s.reload(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *certStore) modTime() time.Time {
	var t time.Time
	for _, f := range []string{s.certFile, s.keyFile} {
		if st, err := os.Stat(f); err == nil && st.ModTime().After(t) {
			t = st.ModTime()
		}
	}
	return t
}

func (s *certStore) reload() error {
	c, err := tls.LoadX509KeyPair(s.certFile, s.keyFile)
	if err != nil {
		return err
	}
	if c.Leaf == nil && len(c.Certificate) > 0 {
		c.Leaf, _ = x509.ParseCertificate(c.Certificate[0])
	}
	s.cert = &c
	s.mod = s.modTime()
	if c.Leaf != nil {
		log.Printf("сертификат: %s, выдан %s, действует до %s", s.certFile,
			c.Leaf.Issuer.CommonName, c.Leaf.NotAfter.Format("2006-01-02 15:04 MST"))
	}
	return nil
}

// GetCertificate — для tls.Config: не чаще раза в 30 секунд проверяет,
// не обновились ли файлы.
func (s *certStore) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.checked) > 30*time.Second {
		s.checked = time.Now()
		if m := s.modTime(); m.After(s.mod) {
			// Файлы могут быть записаны не полностью — при ошибке
			// остаёмся со старым сертификатом и попробуем позже.
			if err := s.reload(); err != nil {
				log.Printf("сертификат не перечитан: %v", err)
			}
		}
	}
	return s.cert, nil
}

// createSelfSigned создаёт самоподписанный сертификат на 10 лет.
func createSelfSigned(stateDir, certFile, keyFile, hosts string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	tmpl := x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "WebDed", Organization: []string{"WebDed"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	for _, h := range strings.Split(hosts, ",") {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if ip := net.ParseIP(h); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600); err != nil {
		return err
	}
	log.Printf("создан самоподписанный сертификат %s для %q", certFile, hosts)
	return nil
}
