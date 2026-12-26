package transport

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hostrules/server/internal/testdb"
	"hostrules/server/model/hostrule"
	hostruleReq "hostrules/server/model/hostrule/request"
	"hostrules/server/service"
	hostruleService "hostrules/server/service/hostrule"

	"hostrules/pkg/agentstream"
	wire "hostrules/pkg/hostrule"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
)

func TestBidiStreamPublishesAndReceivesFlows(t *testing.T) {
	testdb.Open(t)
	services := service.ServiceGroupApp.HostruleServiceGroup
	group := hostrule.ProjectGroup{Name: "test"}
	if err := services.CreateProjectGroup(&group); err != nil {
		t.Fatal(err)
	}
	host, err := services.RegisterHost(hostruleReq.RegisterHost{AgentID: "lab", ProjectGroupID: group.ID, Platform: "linux"})
	if err != nil {
		t.Fatal(err)
	}
	if err := services.SetHostSecurityGroups(hostruleReq.SetHostSecurityGroups{ID: host.ID, SecurityGroupIDs: []uint{1}}); err != nil {
		t.Fatal(err)
	}
	clientCert := issueTestIdentity(t, host.AgentID)
	grpcServer := grpc.NewServer()
	defer grpcServer.Stop()
	agentstream.RegisterControlServer(grpcServer, &Control{})
	server := httptest.NewUnstartedServer(Multiplex(http.NotFoundHandler(), grpcServer))
	server.EnableHTTP2 = true
	// A quiet stream must survive ordinary HTTP request deadlines.
	server.Config.ReadTimeout = 150 * time.Millisecond
	server.Config.WriteTimeout = 150 * time.Millisecond
	server.TLS = &tls.Config{
		ClientCAs:  hostruleService.IdentityPool(),
		ClientAuth: tls.VerifyClientCertIfGiven,
		MinVersion: tls.VersionTLS12,
	}
	server.StartTLS()
	defer server.Close()
	pool := x509.NewCertPool()
	pool.AddCert(server.Certificate())

	plain, err := grpc.NewClient(strings.TrimPrefix(server.URL, "https://"),
		grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12})))
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	denied := metadata.AppendToOutgoingContext(ctx, "x-agent-id", host.AgentID)
	if stream, err := agentstream.NewControlClient(plain).Connect(denied); err == nil {
		if _, err := stream.Recv(); err == nil {
			t.Fatal("stream accepted a connection without a host certificate")
		}
	}

	client, err := grpc.NewClient(strings.TrimPrefix(server.URL, "https://"),
		grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{RootCAs: pool, Certificates: []tls.Certificate{clientCert}, MinVersion: tls.VersionTLS12})))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-agent-id", host.AgentID)
	stream, err := agentstream.NewControlClient(client).Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(agentstream.FromReport(wire.Report{Hostname: "lab", Platform: "linux", Mode: "preview"})); err != nil {
		t.Fatal(err)
	}
	initial, err := stream.Recv()
	if err != nil || initial.GetRevision() != 1 || !initial.GetFiltering() || len(initial.GetSecurityRules()) != 6 {
		t.Fatalf("initial policy: %v; %v", initial, err)
	}
	events := make(chan *agentstream.PolicySnapshot, 1)
	failure := make(chan error, 1)
	go func() {
		policy, err := stream.Recv()
		if err != nil {
			failure <- err
		} else {
			events <- policy
		}
	}()
	// Outlive the HTTP read and write timeouts before the rule changes.
	time.Sleep(225 * time.Millisecond)
	rule := hostrule.SecurityRule{SecurityGroupID: 1, Direction: wire.Egress, Action: wire.Deny, Priority: 1, Protocol: wire.ProtocolAll, CIDR: "192.0.2.0/24"}
	if err := services.CreateSecurityRule(&rule); err != nil {
		t.Fatal(err)
	}
	select {
	case update := <-events:
		if update.GetRevision() != 2 || len(update.GetSecurityRules()) != 7 || update.GetSecurityRules()[0].GetId() != uint64(rule.ID) {
			t.Fatalf("saved snapshot: %v", update)
		}
	case err := <-failure:
		t.Fatal(err)
	case <-time.After(time.Second):
		t.Fatal("saved rule was not pushed to the existing stream")
	}

	for _, direction := range []agentstream.Direction{agentstream.Direction_INBOUND, agentstream.Direction_OUTBOUND} {
		if err := stream.Send(&agentstream.AgentMessage{Payload: &agentstream.AgentMessage_Flows{
			Flows: &agentstream.FlowBatch{Records: []*agentstream.Flow{{
				Direction: direction, Outcome: agentstream.Outcome_ESTABLISHED, Protocol: 6,
				LocalAddress: "192.0.2.10", LocalPort: 443, RemoteAddress: "198.51.100.2", RemotePort: 12345,
			}}},
		}}); err != nil {
			t.Fatal(err)
		}
	}
	first := services.GetFlowList(ctx, hostruleReq.FlowSearch{Wait: true, FlowFilter: hostruleReq.FlowFilter{ProjectGroupID: &group.ID, Direction: "inbound"}})
	second := services.GetFlowList(ctx, hostruleReq.FlowSearch{Wait: true, FlowFilter: hostruleReq.FlowFilter{AgentID: host.AgentID, Direction: "outbound"}})
	if len(first.List) != 1 || len(second.List) != 1 || first.List[0].AgentID != host.AgentID || second.List[0].ProjectGroupID != group.ID {
		t.Fatalf("flow direction/identity: %#v %#v", first, second)
	}
}

func issueTestIdentity(t *testing.T, agentID string) tls.Certificate {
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
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := hostruleService.LoadIdentityCA(certFile, keyFile); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hostruleService.LoadIdentityCA("", "") })
	identity, err := service.ServiceGroupApp.HostruleServiceGroup.IssueHostIdentity(agentID)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := tls.X509KeyPair([]byte(identity.Certificate), []byte(identity.Key))
	if err != nil {
		t.Fatal(err)
	}
	return cert
}
