package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net"
	"net/netip"
	"net/url"
	"os"
	"runtime"
	"slices"
	"sync"
	"time"

	"hostrules/agent/enforcer"
	"hostrules/agent/telemetry"
	"hostrules/agent/xdp"
	"hostrules/pkg/agentstream"
	"hostrules/pkg/hostrule"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
)

var (
	// rollbackAfter is how long newly applied security group rules may keep the control plane unreachable.
	rollbackAfter = 60 * time.Second
	probeEvery    = 5 * time.Second
)

type agentSync struct {
	xdpIface   string
	guard      xdp.Guard
	client     *grpc.ClientConn
	probe      func(context.Context) error
	life       context.Context // outlives individual streams so rollback works while disconnected
	id, cgroup string
	interval   time.Duration
	collector  *telemetry.Queue
	auditLog   *telemetry.AuditLog

	// mu guards the fields below, which the rollback check also changes.
	mu         sync.Mutex
	report     hostrule.Report
	backend    enforcer.Backend
	previous   *hostrule.Policy
	confirmed  *hostrule.Policy // last enforced policy that kept the control plane reachable
	rejected   uint64           // revision rolled back by the anti-lockout check
	generation uint64
}

func dialControl(address, caFile, certFile, keyFile string) (*grpc.ClientConn, func(context.Context) error, error) {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		(u.Path != "/" && u.Path != "") {
		return nil, nil, errors.New("-server must be an absolute URL such as https://policy.example.com")
	}
	var transport credentials.TransportCredentials
	var config *tls.Config
	port := u.Port()
	switch u.Scheme {
	case "http":
		ip, _ := netip.ParseAddr(u.Hostname())
		if !ip.IsLoopback() || caFile != "" {
			return nil, nil, errors.New("HTTPS is required for remote control-plane connections")
		}
		transport = insecure.NewCredentials()
		if port == "" {
			port = "80"
		}
	case "https":
		config = &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.Hostname()}
		if certFile == "" || keyFile == "" {
			return nil, nil, errors.New("HTTPS control-plane connections require -cert-file and -key-file")
		}
		certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, nil, err
		}
		config.Certificates = []tls.Certificate{certificate}
		if caFile != "" {
			pem, err := os.ReadFile(caFile)
			if err != nil {
				return nil, nil, err
			}
			roots, err := x509.SystemCertPool()
			if err != nil || roots == nil {
				roots = x509.NewCertPool()
			}
			if !roots.AppendCertsFromPEM(pem) {
				return nil, nil, errors.New("invalid control-plane CA PEM")
			}
			config.RootCAs = roots
		}
		transport = credentials.NewTLS(config)
		if port == "" {
			port = "443"
		}
	default:
		return nil, nil, errors.New("-server scheme must be HTTPS or local HTTP")
	}
	target := net.JoinHostPort(u.Hostname(), port)
	client, err := grpc.NewClient("dns:///"+target,
		grpc.WithTransportCredentials(transport),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: 45 * time.Second, Timeout: 10 * time.Second}),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(64<<10), grpc.MaxCallSendMsgSize(64<<10)))
	// The probe opens a fresh connection, which existing flows in the firewall state cannot satisfy.
	probe := func(ctx context.Context) error {
		var conn net.Conn
		var err error
		if config != nil {
			conn, err = (&tls.Dialer{Config: config}).DialContext(ctx, "tcp", target)
		} else {
			conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", target)
		}
		if err == nil {
			err = conn.Close()
		}
		return err
	}
	return client, probe, err
}

func (a *agentSync) run(ctx context.Context) {
	a.life = ctx
	delay := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := a.session(ctx)
		if ctx.Err() != nil {
			return
		}
		log.Printf("gRPC stream disconnected: %v", err)
		if time.Since(started) >= a.interval {
			delay = time.Second
		}
		timer := time.NewTimer(delay + time.Duration(rand.Int64N(int64(delay/3))))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		delay = min(delay*2, 30*time.Second)
	}
}

func (a *agentSync) session(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-agent-id", a.id)
	stream, err := agentstream.NewControlClient(a.client).Connect(ctx)
	if err != nil {
		return err
	}
	if a.auditLog != nil {
		a.auditLog.Replay()
	}
	if err := a.sendReport(stream); err != nil {
		return err
	}
	type incoming struct {
		snapshot *agentstream.PolicySnapshot
		err      error
	}
	received := make(chan incoming, 1)
	go func() {
		for {
			snapshot, err := stream.Recv()
			select {
			case received <- incoming{snapshot, err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	heartbeat := time.NewTicker(a.interval)
	defer heartbeat.Stop()
	flush := time.NewTicker(350 * time.Millisecond)
	defer flush.Stop()
	var pending *hostrule.Policy
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case message := <-received:
			if message.err != nil {
				return message.err
			}
			policy, valid := agentstream.ToPolicy(message.snapshot)
			if !valid {
				return errors.New("invalid policy received from control plane")
			}
			if a.apply(policy) {
				pending = nil
			} else {
				pending = &policy
			}
			if err := a.sendReport(stream); err != nil {
				return err
			}
		case <-heartbeat.C:
			if pending != nil && a.apply(*pending) {
				pending = nil
			}
			if err := a.sendReport(stream); err != nil {
				return err
			}
		case <-flush.C:
			batch := a.collector.Batch(64)
			if len(batch) != 0 {
				message := &agentstream.AgentMessage{Payload: &agentstream.AgentMessage_Flows{
					Flows: &agentstream.FlowBatch{Records: batch},
				}}
				if err := stream.Send(message); err != nil {
					a.collector.Drop(len(batch))
					return err
				}
			}
			if a.auditLog != nil {
				events := a.auditLog.Batch(telemetry.MaxAuditBatch)
				if len(events) != 0 {
					message := &agentstream.AgentMessage{Payload: &agentstream.AgentMessage_Audits{
						Audits: &agentstream.AuditBatch{Records: events},
					}}
					if err := stream.Send(message); err != nil {
						return err
					}
				}
			}
		}
	}
}

func (a *agentSync) sendReport(stream agentstream.Control_ConnectClient) error {
	a.mu.Lock()
	a.report.TelemetryStatus, a.report.TelemetryDropped = a.collector.Status()
	a.report.AuditStatus, a.report.Audit = telemetry.AuditPolicy()
	if a.guard != nil && a.report.Protection.Status == "active" {
		if stats, err := a.guard.Stats(); err == nil {
			a.report.Protection = stats
		}
	}
	message := agentstream.FromReport(a.report)
	a.mu.Unlock()
	return stream.Send(message)
}

func sameEnforcement(a, b *hostrule.Policy) bool {
	filtering := func(p *hostrule.Policy) bool { return p != nil && p.Filtering }
	if !filtering(a) || !filtering(b) {
		return filtering(a) == filtering(b)
	}
	return slices.Equal(a.Rules, b.Rules)
}

func (a *agentSync) apply(policy hostrule.Policy) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if policy.Revision == a.rejected {
		a.report.ObservedRevision = &policy.Revision
		return true
	}
	if a.previous != nil && a.previous.Revision == policy.Revision && a.previous.Filtering == policy.Filtering &&
		a.previous.Protection == policy.Protection && slices.Equal(a.previous.Rules, policy.Rules) {
		a.report.Error = ""
		a.report.ObservedRevision = &policy.Revision
		return true
	}
	applied := a.report.AppliedRevision
	report, err := applyPolicy(a.report, policy, &a.backend)
	if guardErr := a.applyProtection(policy.Protection); guardErr != nil {
		err = errors.Join(err, guardErr)
		report.AppliedRevision = applied
		message := []rune(err.Error())
		report.Error = string(message[:min(len(message), 512)])
	}
	report.Protection = a.report.Protection
	a.report = report
	if err != nil {
		log.Printf("policy %d: %v", policy.Revision, err)
		return false
	}
	a.previous = &policy
	log.Printf("policy %d: %s (filtering=%t, %d rules)", policy.Revision, a.report.Mode, policy.Filtering, len(policy.Rules))
	if a.report.Mode == "enforce" {
		a.generation++
		if sameEnforcement(a.confirmed, &policy) {
			a.confirmed = &policy
		} else {
			go a.verify(a.life, a.generation, policy)
		}
	}
	return true
}

// verify keeps newly enforced rules only if the agent can still open a new control-plane connection.
func (a *agentSync) verify(ctx context.Context, generation uint64, policy hostrule.Policy) {
	deadline := time.Now().Add(rollbackAfter)
	for {
		attempt, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := a.probe(attempt)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			a.mu.Lock()
			if a.generation == generation {
				a.confirmed = &policy
			}
			a.mu.Unlock()
			return
		}
		if time.Now().After(deadline) {
			a.rollback(generation, policy, err)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(probeEvery):
		}
	}
}

func (a *agentSync) rollback(generation uint64, policy hostrule.Policy, cause error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.generation != generation {
		return
	}
	target := hostrule.Policy{}
	if a.confirmed != nil {
		target = *a.confirmed
	}
	err := a.backend.Replace(target)
	a.rejected, a.previous = policy.Revision, nil
	a.report.AppliedRevision = nil
	if a.confirmed != nil {
		a.report.AppliedRevision = &a.confirmed.Revision
	}
	restored := "已停止过滤"
	if target.Filtering {
		restored = fmt.Sprintf("已恢复版本 %d 的规则", target.Revision)
	}
	message := fmt.Sprintf("版本 %d 应用后 %d 秒内无法新建到控制面的连接，%s：%v", policy.Revision, int(rollbackAfter.Seconds()), restored, cause)
	if err != nil {
		message += fmt.Sprintf("；回滚失败：%v", err)
	}
	runes := []rune(message)
	a.report.Error = string(runes[:min(len(runes), 512)])
	log.Print(a.report.Error)
}

func (a *agentSync) applyProtection(policy hostrule.Protection) error {
	switch {
	case !policy.Enabled:
		return a.stopProtection("disabled")
	case runtime.GOOS != "linux":
		return a.stopProtection("Linux only")
	case a.report.Mode != "enforce":
		return a.stopProtection("preview")
	case a.xdpIface == "":
		return a.stopProtection("configure a Linux ingress interface")
	}
	newGuard := a.guard == nil
	var err error
	if newGuard {
		a.guard, err = xdp.Open(a.xdpIface)
	}
	if err == nil {
		err = a.guard.Replace(policy)
		if err != nil && newGuard {
			_ = a.guard.Close()
			a.guard = nil
		}
	}
	a.report.Protection.Interface = a.xdpIface
	if err != nil {
		message := []rune(err.Error())
		a.report.Protection.Status = string(message[:min(len(message), 256)])
		return err
	}
	a.report.Protection.Status = "active"
	return nil
}

func (a *agentSync) stopProtection(status string) error {
	a.report.Protection.Status = status
	if a.guard == nil {
		return nil
	}
	err := a.guard.Close()
	a.guard = nil
	return err
}
