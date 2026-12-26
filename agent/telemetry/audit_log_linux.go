//go:build linux

package telemetry

import (
	"bufio"
	"context"
	"io"
	"os"
	"syscall"
	"time"

	"hostrules/pkg/agentstream"
)

const auditLogPath = "/var/log/audit/audit.log"

func (a *AuditLog) Collect(ctx context.Context) {
	var (
		file   *os.File
		reader *bufio.Reader
		inode  uint64
		offset int64
	)
	defer func() {
		if file != nil {
			file.Close()
		}
	}()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		if file == nil {
			opened, current, size, err := openAuditLog()
			if err == nil {
				if err := a.backfill(opened, size); err != nil {
					opened.Close()
				} else if _, err := opened.Seek(size, io.SeekStart); err != nil {
					opened.Close()
				} else {
					file, inode, offset = opened, current, size
					reader = bufio.NewReader(opened)
				}
			}
		} else if replaced, _ := auditLogChanged(inode, offset); replaced {
			file.Close()
			file, reader = nil, nil
		} else {
			for {
				line, err := reader.ReadString('\n')
				if len(line) > 0 && (err == nil || line[len(line)-1] == '\n') {
					offset += int64(len(line))
					if event, ok := ParseAuditLine(line); ok {
						a.remember(event)
					}
				}
				if err != nil {
					break
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *AuditLog) backfill(file *os.File, size int64) error {
	start := size - 128<<10
	if start < 0 {
		start = 0
	}
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		return err
	}
	reader := bufio.NewReader(file)
	if start > 0 {
		_, _ = reader.ReadString('\n')
	}
	events := make([]*agentstream.AuditEvent, 0, auditBackfill)
	for {
		line, err := reader.ReadString('\n')
		if event, ok := ParseAuditLine(line); ok {
			events = append(events, event)
			if len(events) > auditBackfill {
				events = events[len(events)-auditBackfill:]
			}
		}
		if err != nil {
			break
		}
	}
	for _, event := range events {
		a.remember(event)
	}
	return nil
}

func openAuditLog() (*os.File, uint64, int64, error) {
	file, err := os.Open(auditLogPath)
	if err != nil {
		return nil, 0, 0, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, 0, 0, err
	}
	stat, _ := info.Sys().(*syscall.Stat_t)
	var inode uint64
	if stat != nil {
		inode = stat.Ino
	}
	return file, inode, info.Size(), nil
}

func auditLogChanged(inode uint64, offset int64) (bool, int64) {
	info, err := os.Stat(auditLogPath)
	if err != nil {
		return true, 0
	}
	stat, _ := info.Sys().(*syscall.Stat_t)
	if stat != nil && stat.Ino != inode {
		return true, info.Size()
	}
	return info.Size() < offset, info.Size()
}
