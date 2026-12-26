package telemetry

import (
	"encoding/xml"
	"net/netip"
	"strconv"
	"time"

	"hostrules/pkg/agentstream"
)

func parseWFPEvent(raw string) *agentstream.Flow {
	var event struct {
		ID      int `xml:"System>EventID"`
		Created struct {
			Value string `xml:"SystemTime,attr"`
		} `xml:"System>TimeCreated"`
		Fields []struct {
			Name  string `xml:"Name,attr"`
			Value string `xml:",chardata"`
		} `xml:"EventData>Data"`
	}
	if xml.Unmarshal([]byte(raw), &event) != nil {
		return nil
	}
	data := make(map[string]string, len(event.Fields))
	for _, field := range event.Fields {
		data[field.Name] = field.Value
	}
	src, srcErr := netip.ParseAddr(data["SourceAddress"])
	dst, dstErr := netip.ParseAddr(data["DestAddress"])
	srcPort, srcPortErr := strconv.ParseUint(data["SourcePort"], 10, 16)
	dstPort, dstPortErr := strconv.ParseUint(data["DestPort"], 10, 16)
	protocol, protoErr := strconv.ParseUint(data["Protocol"], 10, 8)
	if srcErr != nil || dstErr != nil || srcPortErr != nil || dstPortErr != nil || protoErr != nil || protocol == 0 {
		return nil
	}
	record := &agentstream.Flow{Protocol: uint32(protocol), Application: data["Application"]}
	switch event.ID {
	case 5156:
		record.Outcome = agentstream.Outcome_ALLOWED
	case 5157:
		record.Outcome = agentstream.Outcome_BLOCKED
	default:
		return nil
	}
	switch data["Direction"] {
	case "%%14592":
		record.Direction = agentstream.Direction_INBOUND
		src, dst, srcPort, dstPort = dst, src, dstPort, srcPort
	case "%%14593":
		record.Direction = agentstream.Direction_OUTBOUND
	default:
		return nil
	}
	record.LocalAddress, record.LocalPort = src.Unmap().String(), uint32(srcPort)
	record.RemoteAddress, record.RemotePort = dst.Unmap().String(), uint32(dstPort)
	if when, err := time.Parse(time.RFC3339Nano, event.Created.Value); err == nil {
		record.TimestampUnixNano = when.UnixNano()
	}
	return record
}
