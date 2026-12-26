//go:build darwin && !ios

package localmon

/*
#include <mach/mach.h>
#include <mach/mach_host.h>
#include <mach/processor_info.h>
#include <net/if.h>
#include <net/if_mib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/sysctl.h>

// Ticks of each core: user, system, idle, nice. Returns the number of cores
// written, or -1.
static int core_ticks(unsigned int *out, int max) {
	natural_t n = 0;
	processor_info_array_t info;
	mach_msg_type_number_t count;
	if (host_processor_info(mach_host_self(), PROCESSOR_CPU_LOAD_INFO, &n, &info, &count) != KERN_SUCCESS) {
		return -1;
	}
	int cores = (int)n < max ? (int)n : max;
	for (int i = 0; i < cores; i++) {
		out[i * 4 + 0] = info[i * CPU_STATE_MAX + CPU_STATE_USER];
		out[i * 4 + 1] = info[i * CPU_STATE_MAX + CPU_STATE_SYSTEM];
		out[i * 4 + 2] = info[i * CPU_STATE_MAX + CPU_STATE_IDLE];
		out[i * 4 + 3] = info[i * CPU_STATE_MAX + CPU_STATE_NICE];
	}
	vm_deallocate(mach_task_self(), (vm_address_t)info, count * sizeof(integer_t));
	return cores;
}

// Pages by kind, as Activity Monitor groups them: app memory (anonymous and
// not purgeable), wired, compressed, cached files (file-backed and
// purgeable), free. Returns 0 on success.
static int vm_pages(unsigned long long *app, unsigned long long *wired, unsigned long long *compressed,
                    unsigned long long *cached, unsigned long long *free_, unsigned long long *page) {
	vm_statistics64_data_t vm;
	mach_msg_type_number_t count = HOST_VM_INFO64_COUNT;
	if (host_statistics64(mach_host_self(), HOST_VM_INFO64, (host_info64_t)&vm, &count) != KERN_SUCCESS) {
		return -1;
	}
	unsigned long long internal = vm.internal_page_count;
	*app = internal > vm.purgeable_count ? internal - vm.purgeable_count : 0;
	*wired = vm.wire_count;
	*compressed = vm.compressor_page_count;
	*cached = (unsigned long long)vm.external_page_count + vm.purgeable_count;
	*free_ = (unsigned long long)vm.free_count + vm.speculative_count;
	*page = vm_kernel_page_size;
	return 0;
}

// The interface count for if_row, or -1.
static int if_count(void) {
	int n = 0;
	size_t len = sizeof n;
	int mib[5] = {CTL_NET, PF_LINK, NETLINK_GENERIC, IFMIB_SYSTEM, IFMIB_IFCOUNT};
	if (sysctl(mib, 5, &n, &len, NULL, 0) < 0) {
		return -1;
	}
	return n;
}

// One interface's name and 64-bit byte counters, by row from 1, as netstat
// reads them; the routing sysctl and getifaddrs give 32-bit ones that wrap
// at 4 GB. Returns 0 on success.
static int if_row(int row, char *name, unsigned long long *rx, unsigned long long *tx) {
	struct ifmibdata d;
	size_t len = sizeof d;
	int mib[6] = {CTL_NET, PF_LINK, NETLINK_GENERIC, IFMIB_IFDATA, row, IFDATA_GENERAL};
	if (sysctl(mib, 6, &d, &len, NULL, 0) < 0) {
		return -1;
	}
	strlcpy(name, d.ifmd_name, IFNAMSIZ);
	*rx = d.ifmd_data.ifi_ibytes;
	*tx = d.ifmd_data.ifi_obytes;
	return 0;
}
*/
import "C"

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"davish/internal/sysmon"
)

// maxCores bounds the buffer core_ticks fills; Macs have far fewer.
const maxCores = 256

func snapshot() (sysmon.Snapshot, error) {
	var snap sysmon.Snapshot
	var err error
	if snap.CPU, snap.Cores, err = cpuTimes(); err != nil {
		return sysmon.Snapshot{}, err
	}
	if snap.Mem, err = memory(); err != nil {
		return sysmon.Snapshot{}, err
	}
	boot, err := unix.SysctlTimeval("kern.boottime")
	if err != nil {
		return sysmon.Snapshot{}, fmt.Errorf("kern.boottime: %w", err)
	}
	snap.Uptime = time.Since(time.Unix(boot.Unix())).Seconds()
	// Load and network are extras: a reading the system refuses must not
	// cost the CPU and memory ones.
	snap.Load1, snap.Load5, snap.Load15 = loadavg()
	snap.Ifaces = ifaces()
	if m, err := rootMount(); err == nil {
		snap.Mounts = []sysmon.Mount{m}
	} else {
		return sysmon.Snapshot{}, err
	}
	return snap, nil
}

func cpuTimes() (sysmon.CPUTimes, []sysmon.CPUTimes, error) {
	var buf [maxCores * 4]C.uint
	n := int(C.core_ticks(&buf[0], maxCores))
	if n <= 0 {
		return sysmon.CPUTimes{}, nil, errors.New("host_processor_info failed")
	}
	var all sysmon.CPUTimes
	cores := make([]sysmon.CPUTimes, n)
	for i := range cores {
		c := sysmon.CPUTimes{
			User:   uint64(buf[i*4]),
			System: uint64(buf[i*4+1]),
			Idle:   uint64(buf[i*4+2]),
			Nice:   uint64(buf[i*4+3]),
		}
		cores[i] = c
		all.User += c.User
		all.System += c.System
		all.Idle += c.Idle
		all.Nice += c.Nice
	}
	return all, cores, nil
}

func memory() (sysmon.Memory, error) {
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return sysmon.Memory{}, fmt.Errorf("hw.memsize: %w", err)
	}
	var app, wired, compressed, cached, free, page C.ulonglong
	if C.vm_pages(&app, &wired, &compressed, &cached, &free, &page) != 0 {
		return sysmon.Memory{}, errors.New("host_statistics64 failed")
	}
	ps := uint64(page)
	// Used is what Activity Monitor calls Memory Used; sysmon.Rate takes
	// used as total minus available.
	used := min((uint64(app)+uint64(wired)+uint64(compressed))*ps, total)
	m := sysmon.Memory{
		Total:     total,
		Available: total - used,
		Cache:     uint64(cached) * ps,
		Free:      uint64(free) * ps,
	}
	m.SwapTotal, m.SwapFree = swap()
	return m, nil
}

// swap reads vm.swapusage: total, available and used, as three uint64s at
// the start of struct xsw_usage.
func swap() (total, free uint64) {
	b, err := unix.SysctlRaw("vm.swapusage")
	if err != nil || len(b) < 16 {
		return 0, 0
	}
	return binary.LittleEndian.Uint64(b[0:]), binary.LittleEndian.Uint64(b[8:])
}

// loadavg reads vm.loadavg: three fixed-point uint32s, padding, then the
// scale as a long.
func loadavg() (l1, l5, l15 float64) {
	b, err := unix.SysctlRaw("vm.loadavg")
	if err != nil || len(b) < 24 {
		return 0, 0, 0
	}
	scale := float64(binary.LittleEndian.Uint64(b[16:]))
	if scale == 0 {
		return 0, 0, 0
	}
	at := func(i int) float64 { return float64(binary.LittleEndian.Uint32(b[i*4:])) / scale }
	return at(0), at(1), at(2)
}

// virtualIfaces carry traffic that is already counted on a real interface
// (VPN tunnels, bridges for virtual machines) or never leaves the Mac.
var virtualIfaces = []string{"lo", "utun", "awdl", "llw", "gif", "stf", "anpi", "ap", "bridge", "vmenet"}

func ifaces() []sysmon.NetCounters {
	var out []sysmon.NetCounters
	var name [C.IFNAMSIZ]C.char
	var rx, tx C.ulonglong
	for row := C.int(1); row <= C.if_count(); row++ {
		if C.if_row(row, &name[0], &rx, &tx) != 0 {
			continue
		}
		nm := C.GoString(&name[0])
		if rx == 0 && tx == 0 || hasPrefix(nm, virtualIfaces) {
			continue
		}
		out = append(out, sysmon.NetCounters{Name: nm, Rx: uint64(rx), Tx: uint64(tx)})
	}
	return out
}

func hasPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// dataVolume holds everything but the read-only system on APFS (macOS 10.15
// and later); / itself is the small sealed system volume. Both live in one
// container, so the data volume's numbers are the disk's, as Finder shows.
const dataVolume = "/System/Volumes/Data"

func rootMount() (sysmon.Mount, error) {
	path := dataVolume
	if _, err := os.Stat(path); err != nil {
		path = "/"
	}
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return sysmon.Mount{}, fmt.Errorf("statfs %s: %w", path, err)
	}
	bs := uint64(st.Bsize)
	return mountOf("/", st.Blocks*bs, st.Bfree*bs, st.Bavail*bs), nil
}
