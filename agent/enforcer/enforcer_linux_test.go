package enforcer

import (
	"encoding/binary"
	"net/netip"
	"os"
	"testing"

	"hostrules/pkg/hostrule"
)

const (
	pass = 0
	shot = 2
)

func TestKernelSecurityGroupFilter(t *testing.T) {
	if os.Getenv("HOSTRULE_TC_KERNEL_TEST") != "1" {
		t.Skip("requires a Linux kernel with privileged BPF program testing")
	}
	collection, err := loadFirewall()
	if err != nil {
		t.Fatalf("load collection: %v", err)
	}
	defer collection.Close()
	b := &linuxBackend{collection: collection}
	ingress, egress := collection.Programs["hostrule_ingress"], collection.Programs["hostrule_egress"]
	expect := func(name string, outbound bool, frame []byte, want uint32) {
		t.Helper()
		program := ingress
		if outbound {
			program = egress
		}
		action, _, err := program.Test(frame)
		if err != nil || action != want {
			t.Fatalf("%s: action=%d want=%d error=%v", name, action, want, err)
		}
	}
	rule := func(direction, action string, priority uint8, protocol string, from, to uint16, cidr string) hostrule.SecurityRule {
		return hostrule.SecurityRule{ID: uint64(priority), SecurityRuleInput: hostrule.SecurityRuleInput{
			Direction: direction, Action: action, Priority: priority, Protocol: protocol, PortFrom: from, PortTo: to, CIDR: cidr,
		}}
	}
	load := func(rules ...hostrule.SecurityRule) {
		t.Helper()
		if err := b.load(rules); err != nil {
			t.Fatal(err)
		}
	}

	remote, local := netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("198.51.100.20")
	load(
		rule(hostrule.Ingress, hostrule.Deny, 1, hostrule.ProtocolTCP, 2222, 2222, "192.0.2.0/24"),
		rule(hostrule.Ingress, hostrule.Allow, 1, hostrule.ProtocolTCP, 2000, 2999, "0.0.0.0/0"),
		rule(hostrule.Ingress, hostrule.Allow, 50, hostrule.ProtocolTCP, 22, 22, "0.0.0.0/0"),
		rule(hostrule.Ingress, hostrule.Allow, 60, hostrule.ProtocolTCP, 443, 443, "2001:db8::/32"),
		rule(hostrule.Egress, hostrule.Deny, 1, hostrule.ProtocolAll, 0, 0, "203.0.113.0/24"),
	)
	expect("ingress SSH", false, tcp(remote, local, 40000, 22, 0x02), pass)
	expect("ingress default deny", false, tcp(remote, local, 40000, 80, 0x02), shot)
	expect("deny wins at equal priority", false, tcp(remote, local, 40000, 2222, 0x02), shot)
	expect("port range low edge", false, tcp(remote, local, 40000, 2000, 0x02), pass)
	expect("port range high edge", false, tcp(remote, local, 40000, 2999, 0x02), pass)
	expect("outside port range", false, tcp(remote, local, 40000, 3000, 0x02), shot)
	expect("reply to allowed inbound", true, tcp(local, remote, 22, 40000, 0x12), pass)
	expect("udp default deny", false, udp(remote, local, 5353, 53), shot)

	expect("egress default allow", true, tcp(local, remote, 41000, 80, 0x02), pass)
	expect("reply to outbound", false, tcp(remote, local, 80, 41000, 0x12), pass)
	expect("unsolicited ACK", false, tcp(remote, local, 80, 41001, 0x10), shot)
	blocked := netip.MustParseAddr("203.0.113.9")
	expect("egress deny", true, tcp(local, blocked, 41002, 443, 0x02), shot)
	expect("egress deny all protocols", true, udp(local, blocked, 41003, 53), shot)
	expect("egress DNS", true, udp(local, remote, 41004, 53), pass)
	expect("DNS reply", false, udp(remote, local, 53, 41004), pass)

	remote6, local6 := netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("2001:db8:1::20")
	expect("ipv6 allowed", false, tcp(remote6, local6, 40000, 443, 0x02), pass)
	expect("ipv4 rule ignores ipv6", false, tcp(remote6, local6, 40000, 22, 0x02), shot)
	expect("ipv6 neighbor solicitation", false, icmp(remote6, local6, 135, 0), pass)
	expect("ipv4 ICMP error", false, icmp(remote, local, 3, 0), pass)
	expect("ping without rule", false, icmp(remote, local, 8, 7), shot)
	expect("own ping", true, icmp(local, remote, 8, 9), pass)
	expect("own ping reply", false, icmp(remote, local, 0, 9), pass)

	load(rule(hostrule.Ingress, hostrule.Allow, 1, hostrule.ProtocolICMP, 0, 0, "0.0.0.0/0"))
	expect("ping after switching slots", false, icmp(remote, local, 8, 7), pass)
	expect("previous slot no longer used", false, tcp(remote, local, 40001, 22, 0x02), shot)
	expect("tracked flow survives rule change", false, tcp(remote, local, 40000, 22, 0x10), pass)
	load()
	expect("empty rule set denies inbound", false, tcp(remote, local, 40002, 22, 0x02), shot)
	expect("empty rule set allows outbound", true, tcp(local, remote, 41005, 22, 0x02), pass)
}

func frame(source, destination netip.Addr, protocol uint8, transport []byte) []byte {
	var ip []byte
	ether := uint16(0x0800)
	if source.Is4() {
		ip = make([]byte, 20)
		ip[0], ip[8], ip[9] = 0x45, 64, protocol
		binary.BigEndian.PutUint16(ip[2:], uint16(20+len(transport)))
		s, d := source.As4(), destination.As4()
		copy(ip[12:], s[:])
		copy(ip[16:], d[:])
	} else {
		ether = 0x86DD
		ip = make([]byte, 40)
		ip[0], ip[6], ip[7] = 0x60, protocol, 64
		binary.BigEndian.PutUint16(ip[4:], uint16(len(transport)))
		s, d := source.As16(), destination.As16()
		copy(ip[8:], s[:])
		copy(ip[24:], d[:])
	}
	packet := make([]byte, 14, 14+len(ip)+len(transport))
	binary.BigEndian.PutUint16(packet[12:], ether)
	return append(append(packet, ip...), transport...)
}

func tcp(source, destination netip.Addr, sport, dport uint16, flags uint8) []byte {
	header := make([]byte, 20)
	binary.BigEndian.PutUint16(header, sport)
	binary.BigEndian.PutUint16(header[2:], dport)
	header[12], header[13] = 0x50, flags
	return frame(source, destination, 6, header)
}

func udp(source, destination netip.Addr, sport, dport uint16) []byte {
	header := make([]byte, 8)
	binary.BigEndian.PutUint16(header, sport)
	binary.BigEndian.PutUint16(header[2:], dport)
	binary.BigEndian.PutUint16(header[4:], 8)
	return frame(source, destination, 17, header)
}

func icmp(source, destination netip.Addr, kind uint8, id uint16) []byte {
	header := make([]byte, 8)
	protocol := uint8(1)
	if source.Is6() {
		protocol = 58
		if kind == 8 {
			kind = 128
		} else if kind == 0 {
			kind = 129
		}
	}
	header[0] = kind
	binary.BigEndian.PutUint16(header[4:], id)
	return frame(source, destination, protocol, header)
}
