package enforcer

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"

	"hostrules/pkg/hostrule"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/rlimit"
	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

//go:generate clang -target bpfel -O2 -g -mcpu=v3 -fdebug-prefix-map=.=. -c bpf/firewall.c -o firewall_bpfel.o

//go:embed firewall_bpfel.o
var firewallObject []byte

const (
	maxRules       = hostrule.MaxRulesPerDirection
	filterPriority = 1
	filterHandle   = 0x4852
	filterPrefix   = "hostrule_"
)

var protocols = map[string]uint8{
	hostrule.ProtocolAll: 0, hostrule.ProtocolICMP: 1, hostrule.ProtocolTCP: 6, hostrule.ProtocolUDP: 17,
}

type bpfRule struct {
	Addr, Mask       [16]byte
	PortFrom, PortTo uint16
	Protocol         uint8
	Action           uint8
	Family           uint8
	_                uint8
}

type bpfSlot struct {
	Count [2]uint32
}

type linuxBackend struct {
	collection *ebpf.Collection
	active     uint32
}

func loadFirewall() (*ebpf.Collection, error) {
	if binary.NativeEndian.Uint16([]byte{1, 0}) != 1 {
		return nil, errors.New("this security group build requires a little-endian Linux host")
	}
	if err := rlimit.RemoveMemlock(); err != nil {
		return nil, err
	}
	spec, err := ebpf.LoadCollectionSpecFromReader(bytes.NewReader(firewallObject))
	if err != nil {
		return nil, err
	}
	collection, err := ebpf.NewCollection(spec)
	var verifier *ebpf.VerifierError
	if errors.As(err, &verifier) {
		return nil, fmt.Errorf("load security group filter: %+v", verifier)
	}
	return collection, err
}

func Open() (Backend, error) {
	collection, err := loadFirewall()
	if err != nil {
		return nil, fmt.Errorf("load security group filter: %w", err)
	}
	b := &linuxBackend{collection: collection}
	// Filters left behind by an agent that crashed still enforce its last rules; start clean.
	if err := b.detach(); err != nil {
		collection.Close()
		return nil, err
	}
	return b, nil
}

func (b *linuxBackend) Replace(policy hostrule.Policy) error {
	if !policy.Filtering {
		return b.detach()
	}
	if err := b.load(policy.Rules); err != nil {
		return err
	}
	return b.attach()
}

// load writes the rules to the inactive slot, then switches slots with one atomic word.
func (b *linuxBackend) load(rules []hostrule.SecurityRule) error {
	next := b.active ^ 1
	var slot bpfSlot
	for _, rule := range rules {
		direction := uint32(0)
		if rule.Direction == hostrule.Egress {
			direction = 1
		}
		position := slot.Count[direction]
		if position >= maxRules {
			return fmt.Errorf("each direction allows at most %d rules", maxRules)
		}
		value, err := encodeRule(rule)
		if err != nil {
			return err
		}
		if err := b.collection.Maps["rules"].Put(next*2*maxRules+direction*maxRules+position, value); err != nil {
			return fmt.Errorf("write security group rule: %w", err)
		}
		slot.Count[direction]++
	}
	if err := b.collection.Maps["slots"].Put(next, slot); err != nil {
		return fmt.Errorf("write security group slot: %w", err)
	}
	if err := b.collection.Maps["active"].Put(uint32(0), next); err != nil {
		return fmt.Errorf("switch security group slot: %w", err)
	}
	b.active = next
	return nil
}

func encodeRule(rule hostrule.SecurityRule) (bpfRule, error) {
	prefix, err := netip.ParsePrefix(rule.CIDR)
	protocol, known := protocols[rule.Protocol]
	if err != nil || !known || prefix != prefix.Masked() {
		return bpfRule{}, fmt.Errorf("invalid security group rule %d", rule.ID)
	}
	value := bpfRule{PortFrom: rule.PortFrom, PortTo: rule.PortTo, Protocol: protocol, Action: 2, Family: 6}
	if rule.Action == hostrule.Allow {
		value.Action = 1
	}
	address := prefix.Addr().AsSlice()
	if prefix.Addr().Is4() {
		value.Family = 4
	}
	copy(value.Addr[:], address)
	for bit := range prefix.Bits() {
		value.Mask[bit/8] |= 0x80 >> (bit % 8)
	}
	return value, nil
}

// physicalLinks returns Ethernet devices backed by hardware, skipping bridges, veths and tunnels.
func physicalLinks() ([]netlink.Link, error) {
	links, err := netlink.LinkList()
	if err != nil {
		return nil, fmt.Errorf("list network interfaces: %w", err)
	}
	var physical []netlink.Link
	for _, link := range links {
		attrs := link.Attrs()
		if attrs.Flags&net.FlagLoopback != 0 || attrs.EncapType != "ether" || len(attrs.HardwareAddr) != 6 {
			continue
		}
		if _, err := os.Stat("/sys/class/net/" + attrs.Name + "/device"); err == nil {
			physical = append(physical, link)
		}
	}
	if len(physical) == 0 {
		return nil, errors.New("no physical network interface found for security group filtering")
	}
	return physical, nil
}

func (b *linuxBackend) attach() error {
	links, err := physicalLinks()
	if err != nil {
		return err
	}
	for _, link := range links {
		index := link.Attrs().Index
		qdisc := &netlink.GenericQdisc{
			QdiscAttrs: netlink.QdiscAttrs{LinkIndex: index, Handle: netlink.MakeHandle(0xffff, 0), Parent: netlink.HANDLE_CLSACT},
			QdiscType:  "clsact",
		}
		if err := netlink.QdiscAdd(qdisc); err != nil && !errors.Is(err, unix.EEXIST) {
			return fmt.Errorf("add clsact to %s: %w", link.Attrs().Name, err)
		}
		for _, hook := range []struct {
			parent  uint32
			program string
		}{{netlink.HANDLE_MIN_INGRESS, "hostrule_ingress"}, {netlink.HANDLE_MIN_EGRESS, "hostrule_egress"}} {
			filter := &netlink.BpfFilter{
				FilterAttrs: netlink.FilterAttrs{
					LinkIndex: index, Parent: hook.parent, Handle: filterHandle, Priority: filterPriority, Protocol: unix.ETH_P_ALL,
				},
				Fd: b.collection.Programs[hook.program].FD(), Name: hook.program, DirectAction: true,
			}
			if err := netlink.FilterReplace(filter); err != nil {
				return fmt.Errorf("attach %s to %s: %w", hook.program, link.Attrs().Name, err)
			}
		}
	}
	return nil
}

// detach removes this agent's filters from every interface and leaves other clsact filters alone.
func (b *linuxBackend) detach() error {
	links, err := netlink.LinkList()
	if err != nil {
		return fmt.Errorf("list network interfaces: %w", err)
	}
	var failures []error
	for _, link := range links {
		for _, parent := range []uint32{netlink.HANDLE_MIN_INGRESS, netlink.HANDLE_MIN_EGRESS} {
			filters, err := netlink.FilterList(link, parent)
			if err != nil {
				continue // Interfaces without clsact have nothing to remove.
			}
			for _, filter := range filters {
				if bpf, ok := filter.(*netlink.BpfFilter); ok && strings.HasPrefix(bpf.Name, filterPrefix) {
					if err := netlink.FilterDel(filter); err != nil && !errors.Is(err, unix.ENOENT) {
						failures = append(failures, fmt.Errorf("detach from %s: %w", link.Attrs().Name, err))
					}
				}
			}
		}
	}
	return errors.Join(failures...)
}

func (b *linuxBackend) Close() error {
	err := b.detach()
	b.collection.Close()
	return err
}
