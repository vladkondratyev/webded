package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Сертификат перечитывается после замены файлов (продление certbot).
func TestCertReload(t *testing.T) {
	dir := t.TempDir()
	s, err := newCertStore(dir, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	first, _ := s.GetCertificate(nil)

	// «Продление»: другой сертификат в тех же файлах.
	other := t.TempDir()
	if err := createSelfSigned(other, filepath.Join(other, "c.pem"), filepath.Join(other, "k.pem"), "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	c, _ := os.ReadFile(filepath.Join(other, "c.pem"))
	k, _ := os.ReadFile(filepath.Join(other, "k.pem"))
	os.WriteFile(filepath.Join(dir, "cert.pem"), c, 0o644)
	os.WriteFile(filepath.Join(dir, "key.pem"), k, 0o600)
	future := time.Now().Add(time.Minute)
	os.Chtimes(filepath.Join(dir, "cert.pem"), future, future)

	s.checked = time.Time{} // не ждать 30 секунд
	second, _ := s.GetCertificate(nil)
	if string(first.Certificate[0]) == string(second.Certificate[0]) {
		t.Fatal("сертификат не перечитан")
	}

	// Битый файл — остаётся прежний сертификат.
	os.WriteFile(filepath.Join(dir, "cert.pem"), []byte("garbage"), 0o644)
	later := time.Now().Add(2 * time.Minute)
	os.Chtimes(filepath.Join(dir, "cert.pem"), later, later)
	s.checked = time.Time{}
	third, _ := s.GetCertificate(nil)
	if string(third.Certificate[0]) != string(second.Certificate[0]) {
		t.Fatal("битый файл заменил рабочий сертификат")
	}
}
