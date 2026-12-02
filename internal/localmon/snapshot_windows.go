package localmon

import (
	"errors"
	"fmt"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"

	"davish/internal/sysmon"
)

var (
	modkernel32              = windows.NewLazySystemDLL("kernel32.dll")
	modpsapi                 = windows.NewLazySystemDLL("psapi.dll")
	procGlobalMemoryStatusEx = modkernel32.NewProc("GlobalMemoryStatusEx")
	procGetPerformanceInfo   = modpsapi.NewProc("GetPerformanceInfo")
)

// processorPerformance is SYSTEM_PROCESSOR_PERFORMANCE_INFORMATION, one per
// logical processor, in 100 ns units. Kernel time includes idle time.
type processorPerformance struct {
	IdleTime, KernelTime, UserTime, DpcTime, InterruptTime int64
	InterruptCount                                         uint32
	_                                                      uint32
}

// memoryStatusEx is MEMORYSTATUSEX.
type memoryStatusEx struct {
	Length, MemoryLoad                                 uint32
	TotalPhys, AvailPhys, TotalPageFile, AvailPageFile uint64
	TotalVirtual, AvailVirtual, AvailExtendedVirtual   uint64
}

// performanceInformation is PERFORMANCE_INFORMATION; sizes are in pages.
type performanceInformation struct {
	cb                                                 uint32
	CommitTotal, CommitLimit, CommitPeak               uintptr
	PhysicalTotal, PhysicalAvailable, SystemCache      uintptr
	KernelTotal, KernelPaged, KernelNonpaged, PageSize uintptr
	HandleCount, ProcessCount, ThreadCount             uint32
}

// maxProcessors bounds the buffer NtQuerySystemInformation fills.
const maxProcessors = 256

// Interface flags (NET_IF_INTERFACE_AND_OPER_STATUS_FLAGS): a hardware
// adapter shows up again once per filter driver bound to it, with the same
// counters.
const (
	ifHardware = 1 << 0
	ifFilter   = 1 << 1
)

func snapshot() (sysmon.Snapshot, error) {
	var snap sysmon.Snapshot
	var err error
	if snap.CPU, snap.Cores, err = cpuTimes(); err != nil {
		return sysmon.Snapshot{}, err
	}
	var procs uint32
	if snap.Mem, procs, err = memory(); err != nil {
		return sysmon.Snapshot{}, err
	}
	snap.Procs = int(procs)
	snap.Uptime = windows.DurationSinceBoot().Seconds()
	snap.Ifaces = ifaces()
	m, err := systemDrive()
	if err != nil {
		return sysmon.Snapshot{}, err
	}
	snap.Mounts = []sysmon.Mount{m}
	// Windows has no load average; it stays zero, as on a Windows server.
	return snap, nil
}

func cpuTimes() (sysmon.CPUTimes, []sysmon.CPUTimes, error) {
	var buf [maxProcessors]processorPerformance
	var n uint32
	err := windows.NtQuerySystemInformation(windows.SystemProcessorPerformanceInformation,
		unsafe.Pointer(&buf[0]), uint32(unsafe.Sizeof(buf)), &n) //nolint:gosec // the documented buffer and its size
	if err != nil {
		return sysmon.CPUTimes{}, nil, fmt.Errorf("processor times: %w", err)
	}
	count := int(n) / int(unsafe.Sizeof(buf[0]))
	if count == 0 {
		return sysmon.CPUTimes{}, nil, errors.New("processor times: none")
	}
	var all sysmon.CPUTimes
	cores := make([]sysmon.CPUTimes, count)
	for i, p := range buf[:count] {
		c := sysmon.CPUTimes{
			User:   uint64(max(p.UserTime, 0)),
			System: uint64(max(p.KernelTime-p.IdleTime, 0)),
			Idle:   uint64(max(p.IdleTime, 0)),
		}
		cores[i] = c
		all.User += c.User
		all.System += c.System
		all.Idle += c.Idle
	}
	return all, cores, nil
}

// memory is what Task Manager shows: in use is total minus available, and
// cached is the system cache. It also returns the thread count.
func memory() (sysmon.Memory, uint32, error) {
	ms := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	if r, _, err := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms))); r == 0 { //nolint:gosec // the documented struct
		return sysmon.Memory{}, 0, fmt.Errorf("GlobalMemoryStatusEx: %w", err)
	}
	m := sysmon.Memory{Total: ms.TotalPhys, Available: ms.AvailPhys, Free: ms.AvailPhys}
	// The page file is the commit limit beyond physical memory.
	if ms.TotalPageFile > ms.TotalPhys {
		m.SwapTotal = ms.TotalPageFile - ms.TotalPhys
		m.SwapFree = min(m.SwapTotal, ms.AvailPageFile-min(ms.AvailPhys, ms.AvailPageFile))
	}
	var threads uint32
	pi := performanceInformation{cb: uint32(unsafe.Sizeof(performanceInformation{}))}
	if r, _, _ := procGetPerformanceInfo.Call(uintptr(unsafe.Pointer(&pi)), uintptr(pi.cb)); r != 0 { //nolint:gosec // the documented struct
		m.Cache = min(uint64(pi.SystemCache)*uint64(pi.PageSize), m.Available)
		m.Free = m.Available - m.Cache
		threads = pi.ThreadCount
	}
	return m, threads, nil
}

func ifaces() []sysmon.NetCounters {
	var t *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfTableNormal, &t); err != nil {
		return nil
	}
	defer windows.FreeMibTable(unsafe.Pointer(t)) //nolint:gosec // the table GetIfTable2Ex allocated
	var out []sysmon.NetCounters
	rows := unsafe.Slice(&t.Table[0], t.NumEntries) //nolint:gosec // NumEntries rows follow the header
	for i := range rows {
		r := &rows[i]
		if r.Type == windows.IF_TYPE_SOFTWARE_LOOPBACK ||
			r.InterfaceAndOperStatusFlags&ifHardware == 0 || r.InterfaceAndOperStatusFlags&ifFilter != 0 {
			continue
		}
		if r.InOctets == 0 && r.OutOctets == 0 {
			continue
		}
		out = append(out, sysmon.NetCounters{Name: windows.UTF16ToString(r.Alias[:]), Rx: r.InOctets, Tx: r.OutOctets})
	}
	return out
}

// systemDrive is the drive Windows is installed on, as C:\, the path a
// Windows server's first mount has.
func systemDrive() (sysmon.Mount, error) {
	dir, err := windows.GetWindowsDirectory()
	if err != nil {
		return sysmon.Mount{}, fmt.Errorf("windows directory: %w", err)
	}
	root := filepath.VolumeName(dir) + `\`
	p, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return sysmon.Mount{}, err
	}
	var avail, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(p, &avail, &total, &free); err != nil {
		return sysmon.Mount{}, fmt.Errorf("free space of %s: %w", root, err)
	}
	return mountOf(root, total, free, avail), nil
}
