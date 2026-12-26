package xdp

import (
	"encoding/binary"
	"os"
	"testing"
)

func TestKernelXDPGuard(t *testing.T) {
	if os.Getenv("HOSTRULE_XDP_KERNEL_TEST") != "1" {
		t.Skip("requires a Linux kernel with privileged BPF program testing")
	}
	collection, err := loadGuard()
	if err != nil {
		t.Fatalf("load collection: %+v", err)
	}
	defer collection.Close()
	program := collection.Programs["hostrule_guard"]

	configure := func(limits guardLimits) {
		t.Helper()
		if err := collection.Maps["configuration"].Put(uint32(0), limits); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(packet []byte, want uint32) {
		t.Helper()
		action, _, err := program.Test(packet)
		if err != nil || action != want {
			t.Fatalf("action=%d want=%d error=%v", action, want, err)
		}
	}

	const drop, pass = 1, 2
	configure(guardLimits{SYNSource: 1, UDPSource: 1, ICMPSource: 1})
	for _, fixture := range []struct {
		protocol, flags uint8
		ipv6            bool
	}{
		{6, 2, false}, {17, 0, false}, {1, 8, false}, {6, 2, true}, {17, 0, true}, {58, 128, true},
	} {
		packet := testFrame(fixture.ipv6, fixture.protocol, fixture.flags, 1, 443)
		expect(packet, pass)
		expect(packet, drop)
	}
	expect(testFrame(false, 6, 0x10, 1, 443), pass)
	expect(testFrame(true, 58, 135, 1, 0), pass)
	expect(testFrame(false, 1, 3, 1, 0), pass)

	configure(guardLimits{ScanTargets: 2})
	expect(testFrame(false, 6, 2, 2, 80), pass)
	expect(testFrame(false, 6, 2, 2, 80), pass)
	expect(testFrame(false, 6, 2, 2, 443), pass)
	expect(testFrame(false, 6, 2, 2, 8080), drop)

	configure(guardLimits{SYNTotal: 1, UDPTotal: 1, ICMPTotal: 1})
	for _, kind := range []struct{ protocol, flags uint8 }{{6, 2}, {17, 0}, {1, 8}} {
		expect(testFrame(false, kind.protocol, kind.flags, 3, 443), pass)
		expect(testFrame(false, kind.protocol, kind.flags, 4, 443), drop)
	}
	guard := &linuxGuard{collection: collection}
	stats, err := guard.Stats()
	if err != nil || stats.SYN != 2 || stats.UDP != 3 || stats.ICMP != 3 || stats.Scan != 1 || stats.Connection != 1 {
		t.Fatalf("drop stats: %#v error=%v", stats, err)
	}
}

func testFrame(ipv6 bool, protocol, flags, source uint8, port uint16) []byte {
	ipSize := 20
	if ipv6 {
		ipSize = 40
	}
	frame := make([]byte, 14+ipSize+20)
	ip := frame[14:]
	if ipv6 {
		binary.BigEndian.PutUint16(frame[12:], 0x86DD)
		ip[0], ip[6], ip[7] = 0x60, protocol, 64
		binary.BigEndian.PutUint16(ip[4:], 20)
		ip[8], ip[23], ip[24], ip[39] = 0xfd, source, 0xfd, 20
	} else {
		binary.BigEndian.PutUint16(frame[12:], 0x0800)
		ip[0], ip[8], ip[9] = 0x45, 64, protocol
		binary.BigEndian.PutUint16(ip[2:], 40)
		copy(ip[12:], []byte{192, 0, 2, source, 192, 0, 2, 20})
	}
	body := ip[ipSize:]
	if protocol == 6 || protocol == 17 {
		binary.BigEndian.PutUint16(body[2:], port)
		body[12], body[13] = 0x50, flags
	} else {
		body[0] = flags
	}
	return frame
}
