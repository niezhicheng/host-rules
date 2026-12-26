package hostrule

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hostrules/server/global"
	"hostrules/server/model/hostrule"
	hostruleReq "hostrules/server/model/hostrule/request"

	"github.com/glebarez/sqlite"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func writeIdentityCA(t *testing.T) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test agent CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certFile := filepath.Join(dir, "ca.crt")
	keyFile := filepath.Join(dir, "ca.key")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := LoadIdentityCA(certFile, keyFile); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = LoadIdentityCA("", "") })
}

func TestIssueAndAuthenticateHostCertificate(t *testing.T) {
	global.GVA_LOG = zap.NewNop()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "hostrules.db")), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&hostrule.Host{}); err != nil {
		t.Fatal(err)
	}
	global.GVA_DB = db
	writeIdentityCA(t)
	if _, err := (&HostService{}).RegisterHost(hostruleReq.RegisterHost{AgentID: "lab-01", Platform: "linux"}); err != nil {
		t.Fatal(err)
	}
	identity, err := (&HostService{}).IssueHostIdentity("lab-01")
	if err != nil || identity.Certificate == "" || identity.Key == "" {
		t.Fatalf("issue: %+v %v", identity, err)
	}
	block, _ := pem.Decode([]byte(identity.Certificate))
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := (&HostService{}).AuthenticateCertificate(cert); !ok || id != "lab-01" {
		t.Fatalf("authenticate: %q %v", id, ok)
	}
	next, err := (&HostService{}).IssueHostIdentity("lab-01")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := (&HostService{}).AuthenticateCertificate(cert); ok {
		t.Fatal("previous certificate still accepted")
	}
	block, _ = pem.Decode([]byte(next.Certificate))
	cert, err = x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := (&HostService{}).AuthenticateCertificate(cert); !ok || id != "lab-01" {
		t.Fatalf("reissued certificate: %q %v", id, ok)
	}
}
