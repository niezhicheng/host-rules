package telemetry

import "testing"

func TestParseAuditLineReadsLoginEvent(t *testing.T) {
	line := "type=USER_LOGIN msg=audit(1798251080.493:1021709): pid=2148955 uid=0 auid=0 ses=89 msg='op=login id=0 exe=\"/usr/sbin/sshd\" hostname=? addr=192.168.0.202 terminal=ssh res=success'\x1dUID=\"root\" AUID=\"root\" ID=\"root\""
	event, ok := ParseAuditLine(line)
	if !ok {
		t.Fatal("login event was rejected")
	}
	if event.GetType() != "USER_LOGIN" || event.GetSerial() != 1021709 || event.GetResult() != "success" {
		t.Fatalf("event = %+v", event)
	}
	if event.GetAccount() != "root" || event.GetAddress() != "192.168.0.202" || event.GetExecutable() != "/usr/sbin/sshd" {
		t.Fatalf("event fields = %+v", event)
	}
	if event.GetTimestampUnixNano() != 1798251080493000000 {
		t.Fatalf("timestamp = %d", event.GetTimestampUnixNano())
	}
}

func TestParseAuditLineSkipsProcessTitle(t *testing.T) {
	if _, ok := ParseAuditLine(`type=PROCTITLE msg=audit(1798251080.493:1021709): proctitle=73736864`); ok {
		t.Fatal("process title was reported")
	}
}
