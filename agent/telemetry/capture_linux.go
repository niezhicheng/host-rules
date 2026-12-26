package telemetry

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"time"

	"hostrules/pkg/agentstream"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/asm"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/ringbuf"
	"github.com/cilium/ebpf/rlimit"
	"golang.org/x/sys/unix"
)

const (
	activeEstablished  = 4
	passiveEstablished = 5
	flowSampleSize     = 48
)

func capture(ctx context.Context, cgroup string, emit func(*agentstream.Flow), status func(string)) error {
	cgroup, err := resolveCaptureScope(cgroup)
	if err != nil {
		return err
	}
	group, err := os.Open(cgroup)
	if err != nil {
		return err
	}
	defer group.Close()
	var fs unix.Statfs_t
	if err := unix.Fstatfs(int(group.Fd()), &fs); err != nil {
		return err
	}
	if fs.Type != unix.CGROUP2_SUPER_MAGIC {
		return errors.New("connection capture requires cgroup v2")
	}
	if err := rlimit.RemoveMemlock(); err != nil {
		return err
	}
	events, err := ebpf.NewMap(&ebpf.MapSpec{Name: "hostrule_flows", Type: ebpf.RingBuf, MaxEntries: 1 << 20})
	if err != nil {
		return fmt.Errorf("create connection ring buffer: %w", err)
	}
	defer events.Close()
	reader, err := ringbuf.NewReader(events)
	if err != nil {
		return err
	}
	defer reader.Close()
	program, err := ebpf.NewProgram(&ebpf.ProgramSpec{
		Name: "hostrule_flows", Type: ebpf.SockOps, AttachType: ebpf.AttachCGroupSockOps,
		License: "Dual MIT/GPL", Instructions: flowProgram(events.FD()),
	})
	if err != nil {
		var verifier *ebpf.VerifierError
		if errors.As(err, &verifier) {
			return fmt.Errorf("load connection capture: %+v", verifier)
		}
		return err
	}
	defer program.Close()
	hook, err := link.AttachRawLink(link.RawLinkOptions{Target: int(group.Fd()), Program: program, Attach: ebpf.AttachCGroupSockOps})
	if err != nil {
		return fmt.Errorf("attach connection capture: %w", err)
	}
	defer hook.Close()
	stop := context.AfterFunc(ctx, func() { reader.Close() })
	defer stop()
	status("active")
	for ctx.Err() == nil {
		record, err := reader.Read()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if flow := decodeSample(record.RawSample); flow != nil {
			emit(flow)
		}
	}
	return nil
}

func decodeSample(sample []byte) *agentstream.Flow {
	if len(sample) < flowSampleSize {
		return nil
	}
	var direction agentstream.Direction
	switch binary.NativeEndian.Uint32(sample[0:4]) {
	case activeEstablished:
		direction = agentstream.Direction_OUTBOUND
	case passiveEstablished:
		direction = agentstream.Direction_INBOUND
	default:
		return nil
	}
	var local, remote netip.Addr
	switch binary.NativeEndian.Uint32(sample[4:8]) {
	case unix.AF_INET:
		local = netip.AddrFrom4([4]byte(sample[16:20]))
		remote = netip.AddrFrom4([4]byte(sample[32:36]))
	case unix.AF_INET6:
		local = netip.AddrFrom16([16]byte(sample[16:32]))
		remote = netip.AddrFrom16([16]byte(sample[32:48]))
	default:
		return nil
	}
	return &agentstream.Flow{
		TimestampUnixNano: time.Now().UnixNano(), Direction: direction, Outcome: agentstream.Outcome_ESTABLISHED,
		Protocol: unix.IPPROTO_TCP, LocalAddress: local.Unmap().String(), RemoteAddress: remote.Unmap().String(),
		LocalPort: binary.NativeEndian.Uint32(sample[8:12]), RemotePort: binary.NativeEndian.Uint32(sample[12:16]),
	}
}

func flowProgram(eventsFD int) asm.Instructions {
	// The offsets below follow the Linux UAPI struct bpf_sock_ops.
	const (
		family     = 20
		remote4    = 24
		local4     = 28
		remote6    = 32
		local6     = 48
		remotePort = 64
		localPort  = 68
		sample     = -flowSampleSize
	)
	program := asm.Instructions{
		asm.LoadMem(asm.R2, asm.R1, 0, asm.Word),
		asm.JEq.Imm(asm.R2, activeEstablished, "record"),
		asm.JNE.Imm(asm.R2, passiveEstablished, "done"),
		asm.StoreMem(asm.RFP, sample, asm.R2, asm.Word).WithSymbol("record"),
		asm.LoadMem(asm.R2, asm.R1, family, asm.Word),
		asm.StoreMem(asm.RFP, sample+4, asm.R2, asm.Word),
		asm.LoadMem(asm.R3, asm.R1, localPort, asm.Word),
		asm.StoreMem(asm.RFP, sample+8, asm.R3, asm.Word),
		asm.LoadMem(asm.R3, asm.R1, remotePort, asm.Word),
		asm.HostTo(asm.BE, asm.R3, asm.Word),
		asm.StoreMem(asm.RFP, sample+12, asm.R3, asm.Word),
		asm.JEq.Imm(asm.R2, unix.AF_INET, "ipv4"),
		asm.JNE.Imm(asm.R2, unix.AF_INET6, "done"),
	}
	for offset := int16(0); offset < 16; offset += 4 {
		program = append(program,
			asm.LoadMem(asm.R3, asm.R1, local6+offset, asm.Word),
			asm.StoreMem(asm.RFP, sample+16+offset, asm.R3, asm.Word),
			asm.LoadMem(asm.R3, asm.R1, remote6+offset, asm.Word),
			asm.StoreMem(asm.RFP, sample+32+offset, asm.R3, asm.Word),
		)
	}
	return append(program,
		asm.Ja.Label("emit"),
		asm.StoreImm(asm.RFP, sample+16, 0, asm.DWord).WithSymbol("ipv4"),
		asm.StoreImm(asm.RFP, sample+24, 0, asm.DWord),
		asm.StoreImm(asm.RFP, sample+32, 0, asm.DWord),
		asm.StoreImm(asm.RFP, sample+40, 0, asm.DWord),
		asm.LoadMem(asm.R3, asm.R1, local4, asm.Word),
		asm.StoreMem(asm.RFP, sample+16, asm.R3, asm.Word),
		asm.LoadMem(asm.R3, asm.R1, remote4, asm.Word),
		asm.StoreMem(asm.RFP, sample+32, asm.R3, asm.Word),
		asm.LoadMapPtr(asm.R1, eventsFD).WithSymbol("emit"),
		asm.Mov.Reg(asm.R2, asm.RFP),
		asm.Add.Imm(asm.R2, sample),
		asm.Mov.Imm(asm.R3, flowSampleSize),
		asm.Mov.Imm(asm.R4, 0),
		asm.FnRingbufOutput.Call(),
		asm.Mov.Imm(asm.R0, 1).WithSymbol("done"),
		asm.Return(),
	)
}
