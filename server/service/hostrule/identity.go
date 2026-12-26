package hostrule

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"time"

	"hostrules/server/global"
	"hostrules/server/model/hostrule"
	hostruleRes "hostrules/server/model/hostrule/response"

	wire "hostrules/pkg/hostrule"
)

const identityLifetime = 10 * 365 * 24 * time.Hour

var identity struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pool *x509.CertPool
}

// LoadIdentityCA loads the CA that issues and verifies Agent client certificates.
func LoadIdentityCA(certFile, keyFile string) error {
	identity.cert, identity.key, identity.pool = nil, nil, nil
	if certFile == "" && keyFile == "" {
		return nil
	}
	if certFile == "" || keyFile == "" {
		return errors.New("agent.identity-ca 和 agent.identity-key 须同时设置")
	}
	certPEM, err := os.ReadFile(certFile)
	if err != nil {
		return err
	}
	keyPEM, err := os.ReadFile(keyFile)
	if err != nil {
		return err
	}
	certBlock, _ := pem.Decode(certPEM)
	keyBlock, _ := pem.Decode(keyPEM)
	if certBlock == nil || keyBlock == nil {
		return errors.New("Agent 身份 CA 不是有效的 PEM")
	}
	cert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil || !cert.IsCA {
		return errors.New("Agent 身份 CA 证书无效")
	}
	key, err := parseIdentityKey(keyBlock.Bytes)
	if err != nil {
		return err
	}
	pub, ok := cert.PublicKey.(*ecdsa.PublicKey)
	if !ok || !pub.Equal(&key.PublicKey) {
		return errors.New("Agent 身份 CA 证书和私钥不匹配")
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	identity.cert, identity.key, identity.pool = cert, key, pool
	return nil
}

func parseIdentityKey(der []byte) (*ecdsa.PrivateKey, error) {
	if key, err := x509.ParseECPrivateKey(der); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, errors.New("Agent 身份 CA 私钥无效")
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("Agent 身份 CA 私钥须为 ECDSA")
	}
	return key, nil
}

// IdentityPool returns the CA pool used to verify Agent client certificates.
func IdentityPool() *x509.CertPool {
	return identity.pool
}

// IdentityReady reports whether the control plane can issue Agent certificates.
func IdentityReady() bool {
	return identity.cert != nil && identity.key != nil && identity.pool != nil
}

func certificateFingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return hex.EncodeToString(sum[:])
}

// IssueHostIdentity creates a new client certificate for a registered host and revokes the previous one.
func (s *HostService) IssueHostIdentity(agentID string) (hostruleRes.HostIdentity, error) {
	var res hostruleRes.HostIdentity
	if !IdentityReady() {
		return res, errors.New("控制面尚未配置 Agent 身份 CA")
	}
	if !wire.ValidAgentID(agentID) {
		return res, ErrHostID
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	var host hostrule.Host
	if err := global.GVA_DB.Where("agent_id = ?", agentID).First(&host).Error; err != nil {
		return res, ErrHost
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return res, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return res, err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: agentID},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.Add(identityLifetime),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, identity.cert, &key.PublicKey, identity.key)
	if err != nil {
		return res, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return res, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return res, err
	}
	fingerprint := certificateFingerprint(cert)
	if err := global.GVA_DB.Model(&hostrule.Host{}).Where("id = ?", host.ID).Updates(map[string]any{
		"cert_serial":      serial.Text(16),
		"cert_fingerprint": fingerprint,
	}).Error; err != nil {
		return res, err
	}
	res.AgentID = agentID
	res.Certificate = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	res.Key = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	return res, nil
}

// AuthenticateCertificate checks that the client certificate was issued for a registered host and is still current.
func (s *HostService) AuthenticateCertificate(cert *x509.Certificate) (string, bool) {
	if cert == nil || !IdentityReady() {
		return "", false
	}
	if _, err := cert.Verify(x509.VerifyOptions{
		Roots:     identity.pool,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}); err != nil {
		return "", false
	}
	agentID := cert.Subject.CommonName
	if !wire.ValidAgentID(agentID) {
		return "", false
	}
	var host hostrule.Host
	if err := global.GVA_DB.Select("agent_id", "cert_fingerprint").Where("agent_id = ?", agentID).First(&host).Error; err != nil {
		return "", false
	}
	fingerprint := certificateFingerprint(cert)
	if host.CertFingerprint == "" || subtle.ConstantTimeCompare([]byte(host.CertFingerprint), []byte(fingerprint)) != 1 {
		return "", false
	}
	return agentID, true
}

// Registered reports whether the agent ID belongs to a host.
func (s *HostService) Registered(agentID string) bool {
	_, ok := lookupHost(agentID)
	return ok
}

func lookupHost(agentID string) (host hostrule.Host, ok bool) {
	if !wire.ValidAgentID(agentID) {
		return host, false
	}
	if err := global.GVA_DB.Where("agent_id = ?", agentID).First(&host).Error; err != nil {
		return host, false
	}
	return host, true
}
