package transport

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"hostrules/pkg/agentstream"
	"hostrules/server/service"
	hostruleService "hostrules/server/service/hostrule"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	agentService = service.ServiceGroupApp.HostruleServiceGroup.AgentService
	flowService  = service.ServiceGroupApp.HostruleServiceGroup.FlowService
	auditService = service.ServiceGroupApp.HostruleServiceGroup.AuditService
)

// Control serves the agent stream: policy snapshots down, heartbeats and connection records up.
type Control struct {
	agentstream.UnimplementedControlServer
	active sync.Map
}

type connection struct{ cancel context.CancelFunc }

func (c *Control) Connect(stream agentstream.Control_ConnectServer) error {
	id, ok := AgentIdentity(stream.Context())
	if !ok {
		return status.Error(codes.Unauthenticated, "agent credentials required")
	}
	policy, changes, allowed := agentService.Policy(id)
	if !allowed {
		return status.Error(codes.Unauthenticated, "invalid agent credentials")
	}

	ctx, cancel := context.WithCancel(stream.Context())
	conn := &connection{cancel: cancel}
	if previous, exists := c.active.Swap(id, conn); exists {
		previous.(*connection).cancel()
	}
	defer func() {
		cancel()
		c.active.CompareAndDelete(id, conn)
	}()

	type received struct {
		message *agentstream.AgentMessage
		err     error
	}
	messages := make(chan received, 1)
	go func() {
		for {
			msg, err := stream.Recv()
			select {
			case messages <- received{msg, err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	timeout := time.NewTimer(85 * time.Second)
	defer timeout.Stop()
	// Bound ingestion per authenticated connection and tolerate bursts of full batches.
	quota := time.NewTicker(time.Second)
	defer quota.Stop()
	remaining := 256
	if err := stream.Send(agentstream.FromPolicy(policy)); err != nil {
		return err
	}
	sentRevision := policy.Revision
	reported := false

	for {
		select {
		case <-ctx.Done():
			return status.Error(codes.Canceled, "agent stream closed or replaced")
		case <-timeout.C:
			return status.Error(codes.DeadlineExceeded, "agent heartbeat expired")
		case <-quota.C:
			remaining = 256
		case <-changes:
			policy, changes, allowed = agentService.Policy(id)
			if !allowed {
				return status.Error(codes.Unauthenticated, "agent certificate expired")
			}
			if policy.Revision != sentRevision {
				if err := stream.Send(agentstream.FromPolicy(policy)); err != nil {
					return err
				}
				sentRevision = policy.Revision
			}
		case next := <-messages:
			if errors.Is(next.err, io.EOF) {
				return nil
			}
			if next.err != nil {
				return next.err
			}
			switch payload := next.message.GetPayload().(type) {
			case *agentstream.AgentMessage_Heartbeat:
				if payload.Heartbeat == nil {
					return status.Error(codes.InvalidArgument, "empty heartbeat")
				}
				report, valid := agentstream.ToReport(payload.Heartbeat)
				if !valid {
					return status.Error(codes.InvalidArgument, "invalid heartbeat")
				}
				if err := agentService.Report(id, report); err != nil {
					return status.Error(codes.PermissionDenied, err.Error())
				}
				timeout.Reset(85 * time.Second)
				reported = true
			case *agentstream.AgentMessage_Flows:
				records := payload.Flows.GetRecords()
				if !reported || len(records) == 0 || len(records) > hostruleService.MaxFlowBatch {
					return status.Error(codes.InvalidArgument, "invalid connection record batch")
				}
				group, allowed := agentService.ProjectGroup(id)
				if !allowed {
					return status.Error(codes.Unauthenticated, "agent certificate expired")
				}
				if len(records) > remaining {
					return status.Error(codes.ResourceExhausted, "connection record limit exceeded")
				}
				remaining -= len(records)
				flowService.AppendFlows(id, group, records)
			case *agentstream.AgentMessage_Audits:
				records := payload.Audits.GetRecords()
				if !reported || len(records) == 0 || len(records) > hostruleService.MaxAuditBatch {
					return status.Error(codes.InvalidArgument, "invalid audit event batch")
				}
				if _, allowed := agentService.ProjectGroup(id); !allowed {
					return status.Error(codes.Unauthenticated, "agent certificate expired")
				}
				if len(records) > remaining {
					return status.Error(codes.ResourceExhausted, "audit event limit exceeded")
				}
				remaining -= len(records)
				auditService.AppendAudits(id, records)
			default:
				return status.Error(codes.InvalidArgument, "unsupported agent message")
			}
		}
	}
}

// Multiplex routes gRPC requests to the agent stream and everything else to the web router.
func Multiplex(web http.Handler, streams *grpc.Server) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
		if r.ProtoMajor != 2 || (mediaType != "application/grpc" && !strings.HasPrefix(mediaType, "application/grpc+")) {
			web.ServeHTTP(w, r)
			return
		}
		remote, _, _ := net.SplitHostPort(r.RemoteAddr)
		if r.TLS == nil && !net.ParseIP(remote).IsLoopback() {
			http.Error(w, "HTTPS is required", http.StatusForbidden)
			return
		}
		// The web server's request timeouts still apply to ordinary JSON endpoints.
		response := http.NewResponseController(w)
		_ = response.SetReadDeadline(time.Time{})
		_ = response.SetWriteDeadline(time.Time{})
		streams.ServeHTTP(w, r)
	})
}
