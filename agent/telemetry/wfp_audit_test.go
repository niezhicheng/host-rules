package telemetry

import (
	"fmt"
	"testing"

	"hostrules/pkg/agentstream"
)

func TestWFPFlowOrientation(t *testing.T) {
	for _, test := range []struct {
		event     int
		direction string
		local     string
		port      uint32
		outcome   agentstream.Outcome
	}{
		{5156, "%%14592", "192.0.2.10", 443, agentstream.Outcome_ALLOWED},
		{5157, "%%14593", "198.51.100.7", 48123, agentstream.Outcome_BLOCKED},
	} {
		data := fmt.Sprintf(`<Event><System><EventID>%d</EventID><TimeCreated SystemTime="2026-01-01T00:00:00Z"/></System><EventData>
<Data Name="Direction">%s</Data><Data Name="SourceAddress">198.51.100.7</Data><Data Name="SourcePort">48123</Data>
<Data Name="DestAddress">192.0.2.10</Data><Data Name="DestPort">443</Data><Data Name="Protocol">6</Data></EventData></Event>`, test.event, test.direction)
		record := parseWFPEvent(data)
		if record.GetLocalAddress() != test.local || record.GetLocalPort() != test.port || record.GetOutcome() != test.outcome || record.GetTimestampUnixNano() == 0 {
			t.Fatalf("unexpected event %d: %v", test.event, record)
		}
	}
}
