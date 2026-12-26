package xdp

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"net"

	"hostrules/pkg/hostrule"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/rlimit"
)

//go:generate clang -target bpfel -O2 -g -mcpu=v3 -fdebug-prefix-map=.=. -c bpf/guard.c -o guard_bpfel.o

//go:embed guard_bpfel.o
var guardObject []byte

type linuxGuard struct {
	collection *ebpf.Collection
	hook       link.Link
	iface      string
}

type guardLimits struct {
	SYNSource, SYNTotal, UDPSource, UDPTotal, ICMPSource, ICMPTotal, ScanTargets uint32
}

func loadGuard() (*ebpf.Collection, error) {
	if binary.NativeEndian.Uint16([]byte{1, 0}) != 1 {
		return nil, errors.New("this XDP build requires a little-endian Linux host")
	}
	if err := rlimit.RemoveMemlock(); err != nil {
		return nil, err
	}
	spec, err := ebpf.LoadCollectionSpecFromReader(bytes.NewReader(guardObject))
	if err != nil {
		return nil, err
	}
	return ebpf.NewCollection(spec)
}

func Open(name string) (Guard, error) {
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return nil, err
	}
	if iface.Flags&net.FlagLoopback != 0 {
		return nil, errors.New("choose a non-loopback ingress interface")
	}
	collection, err := loadGuard()
	if err != nil {
		var verifier *ebpf.VerifierError
		if errors.As(err, &verifier) {
			return nil, fmt.Errorf("load XDP protection: %+v", verifier)
		}
		return nil, fmt.Errorf("load XDP protection: %w", err)
	}
	hook, err := link.AttachXDP(link.XDPOptions{
		Program: collection.Programs["hostrule_guard"], Interface: iface.Index, Flags: link.XDPGenericMode,
	})
	if err != nil {
		collection.Close()
		return nil, fmt.Errorf("attach XDP to %s: %w", name, err)
	}
	return &linuxGuard{collection: collection, hook: hook, iface: name}, nil
}

func (g *linuxGuard) Replace(policy hostrule.Protection) error {
	if err := policy.Validate(); err != nil {
		return err
	}
	limits := guardLimits{
		SYNSource: policy.SYNSource, SYNTotal: policy.SYNTotal, UDPSource: policy.UDPSource, UDPTotal: policy.UDPTotal,
		ICMPSource: policy.ICMPSource, ICMPTotal: policy.ICMPTotal, ScanTargets: policy.ScanTargets,
	}
	if err := g.collection.Maps["configuration"].Put(uint32(0), limits); err != nil {
		return fmt.Errorf("update XDP policy: %w", err)
	}
	return nil
}

func (g *linuxGuard) Stats() (hostrule.ProtectionReport, error) {
	report := hostrule.ProtectionReport{Status: "active", Interface: g.iface}
	for key, total := range []*uint64{&report.SYN, &report.UDP, &report.ICMP, &report.Scan, &report.Connection} {
		var counters []uint64
		if err := g.collection.Maps["drops"].Lookup(uint32(key), &counters); err != nil {
			return report, err
		}
		for _, value := range counters {
			*total += value
		}
	}
	return report, nil
}

func (g *linuxGuard) Close() error {
	err := g.hook.Close()
	g.collection.Close()
	return err
}
