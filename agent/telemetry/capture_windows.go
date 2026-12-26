package telemetry

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unsafe"

	"hostrules/pkg/agentstream"

	"golang.org/x/sys/windows"
)

var (
	eventAPI     = windows.NewLazySystemDLL("wevtapi.dll")
	evtSubscribe = eventAPI.NewProc("EvtSubscribe")
	evtNext      = eventAPI.NewProc("EvtNext")
	evtRender    = eventAPI.NewProc("EvtRender")
	evtClose     = eventAPI.NewProc("EvtClose")
	auditAPI     = windows.NewLazySystemDLL("advapi32.dll")
	auditQuery   = auditAPI.NewProc("AuditQuerySystemPolicy")
	auditFree    = auditAPI.NewProc("AuditFree")
)

func capture(ctx context.Context, _ string, emit func(*agentstream.Flow), status func(string)) error {
	if enabled, known := connectionAuditEnabled(); known && !enabled {
		return errors.New("Windows Filtering Platform Connection auditing is disabled")
	}
	signal, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(signal)
	channel, _ := windows.UTF16PtrFromString("Security")
	query, _ := windows.UTF16PtrFromString("*[System[(EventID=5156 or EventID=5157)]]")
	const futureEventsOnly = 1
	subscription, _, callErr := evtSubscribe.Call(0, uintptr(signal), uintptr(unsafe.Pointer(channel)),
		uintptr(unsafe.Pointer(query)), 0, 0, 0, futureEventsOnly)
	if subscription == 0 {
		return fmt.Errorf("subscribe to WFP Security log (run as administrator): %w", callErr)
	}
	defer evtClose.Call(subscription)
	status("active")

	var events [16]uintptr
	policyCheck := time.Now().Add(30 * time.Second)
	for ctx.Err() == nil {
		if time.Now().After(policyCheck) {
			if enabled, known := connectionAuditEnabled(); known && !enabled {
				return errors.New("Windows Filtering Platform Connection auditing is disabled")
			}
			policyCheck = time.Now().Add(30 * time.Second)
		}
		wait, err := windows.WaitForSingleObject(signal, 500)
		if err != nil {
			return err
		}
		switch wait {
		case uint32(windows.WAIT_TIMEOUT):
			continue
		case windows.WAIT_OBJECT_0:
		default:
			return fmt.Errorf("unexpected Windows event wait result: %d", wait)
		}
		for ctx.Err() == nil {
			var returned uint32
			success, _, err := evtNext.Call(subscription, uintptr(len(events)), uintptr(unsafe.Pointer(&events[0])),
				0, 0, uintptr(unsafe.Pointer(&returned)))
			if success == 0 {
				if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) || errors.Is(err, windows.ERROR_TIMEOUT) {
					break
				}
				return fmt.Errorf("read WFP Security events: %w", err)
			}
			for _, event := range events[:returned] {
				record := renderEvent(event)
				evtClose.Call(event)
				if record != nil {
					emit(record)
				}
			}
		}
	}
	return nil
}

func connectionAuditEnabled() (bool, bool) {
	guid := windows.GUID{Data1: 0x0cce9226, Data2: 0x69ae, Data3: 0x11d9,
		Data4: [8]byte{0xbe, 0xd3, 0x50, 0x50, 0x54, 0x50, 0x30, 0x30}}
	type auditPolicy struct {
		Subcategory windows.GUID
		Flags       uint32
		Category    windows.GUID
	}
	var policy *auditPolicy
	success, _, _ := auditQuery.Call(uintptr(unsafe.Pointer(&guid)), 1, uintptr(unsafe.Pointer(&policy)))
	if success == 0 || policy == nil {
		return false, false
	}
	defer auditFree.Call(uintptr(unsafe.Pointer(policy)))
	return policy.Flags&3 != 0, true
}

func renderEvent(event uintptr) *agentstream.Flow {
	const renderXML = 1
	var required, properties uint32
	_, _, result := evtRender.Call(0, event, renderXML, 0, 0, uintptr(unsafe.Pointer(&required)),
		uintptr(unsafe.Pointer(&properties)))
	if !errors.Is(result, windows.ERROR_INSUFFICIENT_BUFFER) || required < 2 || required > 256<<10 {
		return nil
	}
	buffer := make([]uint16, (required+1)/2)
	success, _, _ := evtRender.Call(0, event, renderXML, uintptr(len(buffer)*2), uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(unsafe.Pointer(&required)), uintptr(unsafe.Pointer(&properties)))
	if success == 0 {
		return nil
	}
	return parseWFPEvent(windows.UTF16ToString(buffer))
}
