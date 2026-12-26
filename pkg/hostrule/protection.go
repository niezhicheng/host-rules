package hostrule

import "errors"

type Protection struct {
	Enabled     bool   `json:"enabled"`
	SYNSource   uint32 `json:"synSource"`
	SYNTotal    uint32 `json:"synTotal"`
	UDPSource   uint32 `json:"udpSource"`
	UDPTotal    uint32 `json:"udpTotal"`
	ICMPSource  uint32 `json:"icmpSource"`
	ICMPTotal   uint32 `json:"icmpTotal"`
	ScanTargets uint32 `json:"scanTargets"`
}

func DefaultProtection() Protection {
	return Protection{SYNSource: 200, SYNTotal: 5000, UDPSource: 1000, UDPTotal: 20000,
		ICMPSource: 100, ICMPTotal: 1000, ScanTargets: 30}
}

func (p Protection) Validate() error {
	rates := []uint32{p.SYNSource, p.SYNTotal, p.UDPSource, p.UDPTotal, p.ICMPSource, p.ICMPTotal}
	anyEnabled := p.ScanTargets != 0
	for _, value := range rates {
		if value > 1000000 {
			return errors.New("每秒限速必须在 0 到 1,000,000 之间")
		}
		anyEnabled = anyEnabled || value != 0
	}
	if p.ScanTargets > 512 {
		return errors.New("扫描阈值必须在 0 到 512 之间")
	}
	if p.Enabled && !anyEnabled {
		return errors.New("至少需要启用一项入站限速")
	}
	return nil
}

type ProtectionReport struct {
	Status     string `json:"status"`
	Interface  string `json:"interface"`
	SYN        uint64 `json:"syn"`
	UDP        uint64 `json:"udp"`
	ICMP       uint64 `json:"icmp"`
	Scan       uint64 `json:"scan"`
	Connection uint64 `json:"connection"`
}
