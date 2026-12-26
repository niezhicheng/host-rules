package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"hostrules/agent/enforcer"
	"hostrules/agent/telemetry"
	"hostrules/pkg/hostrule"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	server := flag.String("server", "http://127.0.0.1:8080", "gRPC control-plane URL (HTTPS or loopback HTTP)")
	id := flag.String("id", "", "agent ID configured on the server")
	mode := flag.String("mode", "enforce", "enforce applies rules; preview records them without changing the host")
	cgroup := flag.String("cgroup", "", "cgroup v2 directory (Linux enforce mode)")
	interval := flag.Duration("interval", 15*time.Second, "heartbeat interval (5s to 60s)")
	caFile := flag.String("ca-file", os.Getenv("HOSTRULE_AGENT_CA_FILE"), "optional trusted control-plane CA in PEM format")
	certFile := flag.String("cert-file", os.Getenv("HOSTRULE_AGENT_CERT_FILE"), "host client certificate in PEM format")
	keyFile := flag.String("key-file", os.Getenv("HOSTRULE_AGENT_KEY_FILE"), "host client private key in PEM format")
	xdpIface := flag.String("xdp-iface", os.Getenv("HOSTRULE_XDP_IFACE"), "Linux ingress interface for XDP protection")
	capture := flag.Bool("telemetry", true, "collect connection metadata when supported")
	flag.Parse()

	if !hostrule.ValidAgentID(*id) {
		return errors.New("set a valid -id")
	}
	if *mode != "preview" && *mode != "enforce" {
		return errors.New("-mode must be preview or enforce")
	}
	if *mode == "enforce" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		return fmt.Errorf("enforce mode is unavailable on %s", runtime.GOOS)
	}
	if *interval < 5*time.Second || *interval > time.Minute {
		return errors.New("-interval must be between 5s and 60s")
	}
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		return errors.New("could not determine local hostname")
	}
	client, probe, err := dialControl(*server, *caFile, *certFile, *keyFile)
	if err != nil {
		return err
	}
	defer client.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	collector := telemetry.NewQueue()
	if *capture {
		go collector.Collect(ctx, *cgroup)
	} else {
		collector.SetStatus("disabled")
	}
	auditLog := telemetry.NewAuditLog()
	go auditLog.Collect(ctx)
	sync := agentSync{
		client: client, probe: probe, id: *id, cgroup: *cgroup, interval: *interval, collector: collector, auditLog: auditLog, xdpIface: *xdpIface,
		report: hostrule.Report{Hostname: hostname, Platform: runtime.GOOS, Mode: *mode},
	}
	defer func() {
		if sync.guard != nil {
			if err := sync.guard.Close(); err != nil {
				log.Printf("close XDP guard: %v", err)
			}
		}
		if sync.backend != nil {
			if err := sync.backend.Close(); err != nil {
				log.Printf("close enforcement backend: %v", err)
			}
		}
	}()
	log.Printf("agent %s started in %s mode", *id, *mode)
	sync.run(ctx)
	return nil
}

func applyPolicy(report hostrule.Report, policy hostrule.Policy, backend *enforcer.Backend) (hostrule.Report, error) {
	if report.ObservedRevision == nil || *report.ObservedRevision != policy.Revision {
		report.ObservedRevision = &policy.Revision
	}
	var err error
	if report.Mode == "enforce" {
		if *backend == nil {
			*backend, err = enforcer.Open()
		}
		if err == nil {
			err = (*backend).Replace(policy)
		}
		if err == nil {
			report.AppliedRevision = &policy.Revision
		}
	}
	report.Error = ""
	if err != nil {
		msg := []rune(err.Error())
		report.Error = string(msg[:min(len(msg), 512)])
	}
	return report, err
}
