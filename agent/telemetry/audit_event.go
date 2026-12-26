package telemetry

import (
	"strconv"
	"strings"
	"time"

	"hostrules/pkg/agentstream"
)

const (
	maxAuditSummary = 240
	maxAuditField   = 120
)

// ParseAuditLine converts one audit.log record into a reported event.
// PROCTITLE repeats the matching SYSCALL and is skipped.
func ParseAuditLine(line string) (*agentstream.AuditEvent, bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "type=") {
		return nil, false
	}
	typeName, rest, ok := strings.Cut(strings.TrimPrefix(line, "type="), " ")
	if !ok || typeName == "" || typeName == "PROCTITLE" || len(typeName) > 64 {
		return nil, false
	}
	stamp, serial, ok := auditStamp(rest)
	if !ok {
		return nil, false
	}
	summary := auditMessage(line)
	if summary == "" {
		summary = typeName
	}
	return &agentstream.AuditEvent{
		TimestampUnixNano: stamp.UnixNano(),
		Serial:            serial,
		Type:              typeName,
		Result:            clipAudit(auditField(line, "res"), 16),
		Account:           clipAudit(firstAuditField(line, "acct", "UID", "AUID"), maxAuditField),
		Address:           clipAudit(auditAddress(line), maxAuditField),
		Executable:        clipAudit(auditField(line, "exe"), maxAuditField),
		Summary:           clipAudit(summary, maxAuditSummary),
	}, true
}

func auditStamp(rest string) (time.Time, uint64, bool) {
	start := strings.Index(rest, "audit(")
	if start < 0 {
		return time.Time{}, 0, false
	}
	body, _, ok := strings.Cut(rest[start+len("audit("):], ")")
	if !ok {
		return time.Time{}, 0, false
	}
	seconds, serialText, ok := strings.Cut(body, ":")
	if !ok {
		return time.Time{}, 0, false
	}
	serial, err := strconv.ParseUint(serialText, 10, 64)
	if err != nil {
		return time.Time{}, 0, false
	}
	whole, frac, _ := strings.Cut(seconds, ".")
	sec, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return time.Time{}, 0, false
	}
	nsec := int64(0)
	if frac != "" {
		for len(frac) < 9 {
			frac += "0"
		}
		nsec, err = strconv.ParseInt(frac[:9], 10, 64)
		if err != nil {
			return time.Time{}, 0, false
		}
	}
	return time.Unix(sec, nsec).UTC(), serial, true
}

func auditMessage(line string) string {
	if start := strings.Index(line, "msg='"); start >= 0 {
		body := line[start+len("msg='"):]
		if end := strings.Index(body, "'"); end >= 0 {
			return strings.TrimSpace(body[:end])
		}
	}
	if _, rest, ok := strings.Cut(line, "): "); ok {
		return strings.TrimSpace(rest)
	}
	return ""
}

func auditField(line, key string) string {
	token := key + "="
	for {
		index := strings.Index(line, token)
		if index < 0 {
			return ""
		}
		if index > 0 {
			prev := line[index-1]
			if prev != ' ' && prev != '\t' && prev != '\x1d' && prev != '\'' && prev != '"' {
				line = line[index+len(token):]
				continue
			}
		}
		value := line[index+len(token):]
		if strings.HasPrefix(value, "\"") {
			value = value[1:]
			if end := strings.Index(value, "\""); end >= 0 {
				return value[:end]
			}
			return ""
		}
		if end := strings.IndexAny(value, " \t\x1d"); end >= 0 {
			value = value[:end]
		}
		return strings.Trim(value, "'\"")
	}
}

func firstAuditField(line string, keys ...string) string {
	for _, key := range keys {
		if value := auditField(line, key); value != "" && value != "?" {
			return value
		}
	}
	return ""
}

func auditAddress(line string) string {
	value := auditField(line, "addr")
	if value == "" || value == "?" {
		return ""
	}
	return value
}

func clipAudit(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}
