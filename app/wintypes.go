package main

import (
	"fmt"
	"strings"
)

// Win32 ETW structs, laid out to match the x64 C headers (sizes checked in tests).

type guid struct {
	D1     uint32
	D2, D3 uint16
	D4     [8]byte
}

type wnodeHeader struct {
	BufferSize        uint32
	ProviderId        uint32
	HistoricalContext uint64
	TimeStamp         int64
	Guid              guid
	ClientContext     uint32
	Flags             uint32
}

type traceProps struct {
	Wnode               wnodeHeader
	BufferSize          uint32
	MinimumBuffers      uint32
	MaximumBuffers      uint32
	MaximumFileSize     uint32
	LogFileMode         uint32
	FlushTimer          uint32
	EnableFlags         uint32
	AgeLimit            int32
	NumberOfBuffers     uint32
	FreeBuffers         uint32
	EventsLost          uint32
	BuffersWritten      uint32
	LogBuffersLost      uint32
	RealTimeBuffersLost uint32
	LoggerThreadId      uintptr
	LogFileNameOffset   uint32
	LoggerNameOffset    uint32
}

type propsBuf struct {
	p    traceProps
	name [64]uint16
}

type eventTrace struct {
	Header           [6]uint64
	InstanceId       uint32
	ParentInstanceId uint32
	ParentGuid       guid
	MofData          uintptr
	MofLength        uint32
	ClientContext    uint32
}

type traceLogfileHeader struct {
	BufferSize         uint32
	Version            uint32
	ProviderVersion    uint32
	NumberOfProcessors uint32
	EndTime            int64
	TimerResolution    uint32
	MaximumFileSize    uint32
	LogFileMode        uint32
	BuffersWritten     uint32
	LogInstanceGuid    [16]byte
	LoggerName         uintptr
	LogFileName        uintptr
	TimeZone           [172]byte
	BootTime           int64
	PerfFreq           int64
	StartTime          int64
	ReservedFlags      uint32
	BuffersLost        uint32
}

type eventTraceLogfile struct {
	LogFileName         *uint16
	LoggerName          *uint16
	CurrentTime         int64
	BuffersRead         uint32
	ProcessTraceMode    uint32
	CurrentEvent        eventTrace
	LogfileHeader       traceLogfileHeader
	BufferCallback      uintptr
	BufferSize          uint32
	Filled              uint32
	EventsLost          uint32
	EventRecordCallback uintptr
	IsKernelTrace       uint32
	Context             uintptr
}

type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         guid
	HBalloonIcon     uintptr
}

func (g guid) String() string {
	return fmt.Sprintf("%08x-%04x-%04x-%02x%02x-%x", g.D1, g.D2, g.D3, g.D4[0], g.D4[1], g.D4[2:])
}

func parseGUID(s string) (g guid, ok bool) {
	var d4 [8]byte
	var a, b uint64
	n, _ := fmt.Sscanf(strings.ReplaceAll(s, "-", " "), "%08x %04x %04x %04x %012x", &g.D1, &g.D2, &g.D3, &a, &b)
	if n != 5 {
		return g, false
	}
	d4[0], d4[1] = byte(a>>8), byte(a)
	for i := 0; i < 6; i++ {
		d4[2+i] = byte(b >> (40 - 8*i))
	}
	g.D4 = d4
	return g, true
}

type processEntry32 struct {
	Size          uint32
	Usage         uint32
	PID           uint32
	DefaultHeapID uintptr
	ModuleID      uint32
	Threads       uint32
	ParentPID     uint32
	PriClassBase  int32
	Flags         uint32
	ExeFile       [260]uint16
}
