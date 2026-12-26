package transport

import (
	"context"
	"crypto/x509"
	"net"

	"hostrules/server/service"

	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
)

var hostIdentity = service.ServiceGroupApp.HostruleServiceGroup.HostService

// AgentIdentity returns the host ID authenticated for this gRPC connection.
// TLS connections must present the current host certificate. Loopback HTTP may use X-Agent-ID.
func AgentIdentity(ctx context.Context) (string, bool) {
	remote, ok := peer.FromContext(ctx)
	if !ok {
		return "", false
	}
	if info, ok := remote.AuthInfo.(credentials.TLSInfo); ok {
		if len(info.State.PeerCertificates) == 0 {
			return "", false
		}
		id, ok := hostIdentity.AuthenticateCertificate(info.State.PeerCertificates[0])
		if !ok {
			return "", false
		}
		if claimed := metadataAgentID(ctx); claimed != "" && claimed != id {
			return "", false
		}
		return id, true
	}
	host, _, err := net.SplitHostPort(remote.Addr.String())
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return "", false
	}
	id := metadataAgentID(ctx)
	return id, id != "" && hostIdentity.Registered(id)
}

func metadataAgentID(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	ids := md.Get("x-agent-id")
	if len(ids) != 1 {
		return ""
	}
	return ids[0]
}

// CertificateFromRequest returns the verified client certificate, if any.
func CertificateFromRequest(certs []*x509.Certificate) *x509.Certificate {
	if len(certs) == 0 {
		return nil
	}
	return certs[0]
}
