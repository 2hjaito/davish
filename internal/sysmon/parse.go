package sysmon

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// CPUTemp is the CPU's own temperature. It is a pointer on a Snapshot and on
// a Tick because most servers answer nothing: a machine with no sensor shows
// no temperature, and 0 °C is a reading, not an absence.
//
// Max and Crit are the thresholds the sensor itself reports, in °C; 0 means
// it reports none, and nothing is ever filled in from a table of guesses.
type CPUTemp struct {
	Temp float64 `json:"temp"` // °C
	Max  float64 `json:"max,omitempty"`
	Crit float64 `json:"crit,omitempty"`
	// Source names what reported the reading, for the hint under it: the
	// hwmon driver (coretemp, k10temp, cpu_thermal), the thermal zone type
	// (x86_pkg_temp) or ACPI on Windows.
	Source string `json:"source,omitempty"`
	// Label is the channel inside that source: "Package id 0", "Tctl", "Core 2".
	Label string `json:"label,omitempty"`
}

// CPUTimes are the jiffy counters of one /proc/stat cpu line. Guest time is
// already counted in user and nice, so it is left out.
type CPUTimes struct {
	User, Nice, System, Idle, IOWait, IRQ, SoftIRQ, Steal uint64
}

// Total is every jiffy spent in any state.
func (c CPUTimes) Total() uint64 {
	return c.User + c.Nice + c.System + c.Idle + c.IOWait + c.IRQ + c.SoftIRQ + c.Steal
}

func (c CPUTimes) idle() uint64 { return c.Idle + c.IOWait }

// Memory is /proc/meminfo in bytes.
type Memory struct {
	Total, Free, Available uint64
	// Cache is buffers, page cache and reclaimable slab, like free's buff/cache.
	Cache               uint64
	SwapTotal, SwapFree uint64
}

// NetCounters are an interface's cumulative byte counters.
type NetCounters struct {
	Name   string
	Rx, Tx uint64
}

// DiskCounters are a block device's cumulative bytes read and written.
type DiskCounters struct {
	Name          string
	Read, Written uint64
}

// Mount is one filesystem from df, in bytes.
type Mount struct {
	Device string  `json:"device"`
	Path   string  `json:"path"`
	Size   uint64  `json:"size"`
	Used   uint64  `json:"used"`
	Avail  uint64  `json:"avail"`
	Pct    float64 `json:"pct"` // rounded up like df's Capacity
}

// GPU is one GPU, from nvidia-smi, from sysfs (AMD, Intel) or from Windows
// performance counters. Readings the driver does not
// report are -1.
type GPU struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	// Driver is the kernel driver a DRM card runs on (nouveau, amdgpu, i915):
	// it says why a reading is missing, as nvidia-smi's cards have none.
	Driver   string  `json:"driver,omitempty"`
	Util     float64 `json:"util"` // percent
	MemUsed  float64 `json:"memUsed"`
	MemTotal float64 `json:"memTotal"` // bytes
	Temp     float64 `json:"temp"`     // °C
	Power    float64 `json:"power"`    // watts
}

// Snapshot is one reading of collect.sh. Counters are cumulative since boot;
// Rate turns two of them into a Tick.
type Snapshot struct {
	CPU   CPUTimes
	Cores []CPUTimes
	Mem   Memory

	Load1, Load5, Load15 float64
	Procs                int     // processes and threads that exist
	Uptime               float64 // seconds since boot, the clock for every delta

	Ifaces []NetCounters  // interfaces that carry real traffic
	Mounts []Mount        // real filesystems, / first
	Disks  []DiskCounters // whole disks, not partitions
	GPUs   []GPU

	// CPUTemp is nil when no sensor answered: a machine without one, a
	// container without /sys/class/hwmon, or Windows firmware that keeps its
	// ACPI thermal zone to itself.
	CPUTemp *CPUTemp

	// Health is set on the snapshots that check services and containers,
	// every 30 seconds; nil on the others.
	Health *Health
}

// Health is what can break without a number going up: failed services and
// containers that keep restarting.
type Health struct {
	Failed     []string // failed service units
	Containers []ContainerState
}

// ContainerState is one container as docker inspect saw it.
type ContainerState struct {
	Name     string
	Restarts int
	Status   string // running, restarting, exited…
}

// ErrMalformed marks a snapshot that could not be parsed; the stream after
// it is still usable.
var ErrMalformed = errors.New("malformed snapshot")

// Reader splits the collector's output stream into snapshots.
type Reader struct {
	sc *bufio.Scanner
}

// NewReader reads collect.sh output from r.
func NewReader(r io.Reader) *Reader {
	sc := bufio.NewScanner(r)
	// A /proc/[pid]/stat or nvidia-smi line can outgrow the 64KB default on
	// odd systems; one long line must not end the stream.
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	return &Reader{sc: sc}
}

// Next returns the next snapshot, io.EOF at the end of the stream, or an
// error wrapping ErrMalformed for a snapshot that should be skipped.
func (r *Reader) Next() (Snapshot, error) {
	sections, err := r.sections()
	if err != nil {
		return Snapshot{}, err
	}
	snap, err := parseSections(sections)
	if err != nil {
		return Snapshot{}, fmt.Errorf("%w: %w", ErrMalformed, err)
	}
	return snap, nil
}

// sections reads up to the next @@end and groups the lines by @@section.
func (r *Reader) sections() (map[string][]string, error) {
	sections := map[string][]string{}
	current := ""
	for r.sc.Scan() {
		// Windows scripts end lines with CRLF; "@@end\r" must still end.
		line := strings.TrimSuffix(r.sc.Text(), "\r")
		if name, ok := strings.CutPrefix(line, "@@"); ok {
			if name == "end" {
				return sections, nil
			}
			current = name
			sections[current] = nil
			continue
		}
		if current != "" {
			sections[current] = append(sections[current], line)
		}
	}
	if err := r.sc.Err(); err != nil {
		return nil, fmt.Errorf("read script output: %w", err)
	}
	return nil, io.EOF
}

func parseSections(s map[string][]string) (Snapshot, error) {
	snap, err := ParseProc(s)
	if err != nil {
		return Snapshot{}, err
	}
	if snap.Mounts, err = parseDf(s["df"]); err != nil {
		return Snapshot{}, err
	}
	// GPUs are extras: a driver without a reading must not cost the whole
	// snapshot.
	snap.GPUs = parseGPUs(s["gpu"])
	snap.GPUs = append(snap.GPUs, parseDRMGPUs(s["gpudrm"], s["gpuname"], nextGPUIndex(snap.GPUs))...)
	// The CPU temperature is an extra too, and the one reading that is
	// usually absent: no sensor means no CPUTemp, never a 0.
	snap.CPUTemp = parseCPUTemp(s["cputemp"])
	if failed, ok := s["failed"]; ok {
		snap.Health = parseHealth(failed, s["containers"])
	}
	return snap, nil
}

// ParseProc reads the Linux counters every snapshot has, from the files of
// the same names: stat, meminfo, loadavg, uptime and netdev (/proc/net/dev),
// plus diskstats with block (the names in /sys/block) when there are any.
// Mounts, GPUs and Health are left empty. internal/localmon reads the
// computer Davish runs on with it.
func ParseProc(s map[string][]string) (Snapshot, error) {
	var snap Snapshot
	var err error
	if snap.CPU, snap.Cores, err = parseStat(s["stat"]); err != nil {
		return Snapshot{}, err
	}
	if snap.Mem, err = parseMeminfo(s["meminfo"]); err != nil {
		return Snapshot{}, err
	}
	if snap.Load1, snap.Load5, snap.Load15, snap.Procs, err = parseLoadavg(s["loadavg"]); err != nil {
		return Snapshot{}, err
	}
	if snap.Uptime, err = firstFloat(s["uptime"], "uptime"); err != nil {
		return Snapshot{}, err
	}
	if snap.Ifaces, err = parseNetDev(s["netdev"]); err != nil {
		return Snapshot{}, err
	}
	// Disk I/O is an extra: a container without /sys/block must not cost
	// the whole snapshot.
	snap.Disks = parseDiskstats(s["diskstats"], s["block"])
	return snap, nil
}

// parseHealth reads unit names, one per line, and "/name restarts status"
// lines from docker inspect.
func parseHealth(failed, containers []string) *Health {
	h := &Health{}
	for _, l := range failed {
		if u := strings.TrimSpace(l); strings.HasSuffix(u, ".service") {
			h.Failed = append(h.Failed, u)
		}
	}
	for _, l := range containers {
		f := strings.Fields(l)
		if len(f) != 3 {
			continue
		}
		n, err := strconv.Atoi(f[1])
		if err != nil {
			continue
		}
		h.Containers = append(h.Containers, ContainerState{Name: strings.TrimPrefix(f[0], "/"), Restarts: n, Status: f[2]})
	}
	return h
}

// parseStat reads the "cpu" and "cpuN" lines of /proc/stat.
func parseStat(lines []string) (all CPUTimes, cores []CPUTimes, err error) {
	seen := false
	cores = []CPUTimes{}
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) < 5 || !strings.HasPrefix(f[0], "cpu") {
			return CPUTimes{}, nil, fmt.Errorf("stat: unexpected line %q", line)
		}
		var v [8]uint64
		for i, s := range f[1:min(len(f), 9)] {
			if v[i], err = strconv.ParseUint(s, 10, 64); err != nil {
				return CPUTimes{}, nil, fmt.Errorf("stat: %s field %d: %w", f[0], i+1, err)
			}
		}
		t := CPUTimes{v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7]}
		if f[0] == "cpu" {
			all, seen = t, true
		} else {
			cores = append(cores, t)
		}
	}
	if !seen {
		return CPUTimes{}, nil, errors.New("stat: no cpu line")
	}
	return all, cores, nil
}

// parseMeminfo reads /proc/meminfo. Kernels before 3.14 lack MemAvailable;
// free + buffers + cache approximates it there.
func parseMeminfo(lines []string) (Memory, error) {
	kb := map[string]uint64{}
	for _, line := range lines {
		key, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		f := strings.Fields(rest)
		if len(f) == 0 {
			continue
		}
		if n, err := strconv.ParseUint(f[0], 10, 64); err == nil {
			kb[key] = n
		}
	}
	total, ok := kb["MemTotal"]
	if !ok || total == 0 {
		return Memory{}, errors.New("meminfo: no MemTotal")
	}
	available, ok := kb["MemAvailable"]
	if !ok {
		available = kb["MemFree"] + kb["Buffers"] + kb["Cached"]
	}
	return Memory{
		Total:     total * 1024,
		Free:      min(kb["MemFree"], total) * 1024,
		Available: min(available, total) * 1024,
		Cache:     min(kb["Buffers"]+kb["Cached"]+kb["SReclaimable"], total) * 1024,
		SwapTotal: kb["SwapTotal"] * 1024,
		SwapFree:  min(kb["SwapFree"], kb["SwapTotal"]) * 1024,
	}, nil
}

// parseLoadavg reads "0.50 0.40 0.30 1/100 42"; the fourth field is
// running/existing scheduling entities.
func parseLoadavg(lines []string) (l1, l5, l15 float64, procs int, err error) {
	if len(lines) == 0 {
		return 0, 0, 0, 0, errors.New("loadavg: missing")
	}
	f := strings.Fields(lines[0])
	if len(f) < 4 {
		return 0, 0, 0, 0, fmt.Errorf("loadavg: unexpected line %q", lines[0])
	}
	var loads [3]float64
	for i := range loads {
		if loads[i], err = strconv.ParseFloat(f[i], 64); err != nil {
			return 0, 0, 0, 0, fmt.Errorf("loadavg: %w", err)
		}
	}
	if _, total, ok := strings.Cut(f[3], "/"); ok {
		procs, _ = strconv.Atoi(total)
	}
	return loads[0], loads[1], loads[2], procs, nil
}

func firstFloat(lines []string, name string) (float64, error) {
	if len(lines) == 0 {
		return 0, fmt.Errorf("%s: missing", name)
	}
	f := strings.Fields(lines[0])
	if len(f) == 0 {
		return 0, fmt.Errorf("%s: empty", name)
	}
	v, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", name, err)
	}
	return v, nil
}

// virtualPrefixes are interfaces whose traffic is already counted on a
// physical one (container bridges and veth pairs) or never leaves the host.
var virtualPrefixes = []string{"lo", "veth", "docker", "br-", "virbr", "cni", "flannel", "cali", "kube-"}

// parseNetDev reads /proc/net/dev. The name and the first counter can touch
// ("eth0:123"), so split on the colon.
func parseNetDev(lines []string) ([]NetCounters, error) {
	seen := false
	out := []NetCounters{}
	for _, line := range lines {
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue // the two header lines
		}
		name = strings.TrimSpace(name)
		f := strings.Fields(rest)
		if len(f) < 9 {
			return nil, fmt.Errorf("netdev: short line for %s", name)
		}
		seen = true
		if hasAnyPrefix(name, virtualPrefixes) {
			continue
		}
		rx, err1 := strconv.ParseUint(f[0], 10, 64)
		tx, err2 := strconv.ParseUint(f[8], 10, 64)
		if err := errors.Join(err1, err2); err != nil {
			return nil, fmt.Errorf("netdev: %s: %w", name, err)
		}
		// The kernel creates idle tunnel devices (tunl0, gre0, sit0…) that
		// never carry a byte; listing them only buries the real ones.
		if rx == 0 && tx == 0 {
			continue
		}
		out = append(out, NetCounters{Name: name, Rx: rx, Tx: tx})
	}
	if !seen {
		return nil, errors.New("netdev: no interfaces")
	}
	return out, nil
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// driveRoot is the path of a Windows drive in the collector's df output.
var driveRoot = regexp.MustCompile(`^[A-Za-z]:\\$`)

// parseDf reads `df -kP`. -P keeps long device names from wrapping, but a
// device name may still hold spaces, so fields are taken from the right.
// Kept are / and the filesystems on real block devices, once each.
func parseDf(lines []string) ([]Mount, error) {
	if len(lines) < 2 {
		return nil, errors.New("df: missing")
	}
	var root *Mount
	var rest []Mount
	seen := map[string]bool{}
	for _, line := range lines[1:] {
		m, err := parseDfLine(line)
		if err != nil {
			return nil, err
		}
		// A Windows server lists its system drive first, as C:\.
		if m.Path == "/" || (root == nil && driveRoot.MatchString(m.Path)) {
			root = &m
			continue
		}
		if !strings.HasPrefix(m.Device, "/dev/") || strings.HasPrefix(m.Device, "/dev/loop") || seen[m.Device] {
			continue
		}
		seen[m.Device] = true
		rest = append(rest, m)
	}
	if root == nil {
		return nil, errors.New("df: no / filesystem")
	}
	out := []Mount{*root}
	for _, m := range rest {
		// Inside a container the host disk shows up again under bind mounts
		// such as /etc/hosts; identical numbers mean the same filesystem.
		if m.Device == root.Device || (m.Size == root.Size && m.Used == root.Used && m.Avail == root.Avail) {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

func parseDfLine(line string) (Mount, error) {
	f := strings.Fields(line)
	if len(f) < 6 {
		return Mount{}, fmt.Errorf("df: unexpected line %q", line)
	}
	n := len(f)
	var vals [3]uint64
	for i, v := range f[n-5 : n-2] { // size, used, available; capacity and mount follow
		var err error
		if vals[i], err = strconv.ParseUint(v, 10, 64); err != nil {
			return Mount{}, fmt.Errorf("df: %w", err)
		}
	}
	m := Mount{
		Device: strings.Join(f[:n-5], " "),
		Path:   f[n-1],
		Size:   vals[0] * 1024,
		Used:   vals[1] * 1024,
		Avail:  vals[2] * 1024,
	}
	// df's Capacity leaves out the blocks reserved for root.
	if usable := m.Used + m.Avail; usable > 0 {
		m.Pct = math.Ceil(100 * float64(m.Used) / float64(usable))
	}
	return m, nil
}

// pseudoDisks are block devices that are not disks, or whose I/O is already
// counted on the disks underneath (device mapper, software RAID).
var pseudoDisks = []string{"loop", "ram", "zram", "nbd", "dm-", "md", "sr", "fd"}

// sectorSize is the unit of /proc/diskstats, whatever the disk's own.
const sectorSize = 512

// parseDiskstats sums whole disks only: /sys/block lists them, and leaving
// out partitions keeps every byte counted once.
func parseDiskstats(lines, block []string) []DiskCounters {
	whole := map[string]bool{}
	for _, name := range block {
		whole[strings.TrimSpace(name)] = true
	}
	out := []DiskCounters{}
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) < 10 {
			continue
		}
		name := f[2]
		if !whole[name] || hasAnyPrefix(name, pseudoDisks) {
			continue
		}
		read, err1 := strconv.ParseUint(f[5], 10, 64)
		written, err2 := strconv.ParseUint(f[9], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		out = append(out, DiskCounters{Name: name, Read: read * sectorSize, Written: written * sectorSize})
	}
	return out
}

// parseGPUs reads nvidia-smi's CSV: index, name, util %, memory used and
// total in MiB, temperature, power in W. The name may hold a comma, so the
// numbers are taken from both ends.
func parseGPUs(lines []string) []GPU {
	out := []GPU{}
	for _, line := range lines {
		f := strings.Split(line, ",")
		if len(f) < 7 {
			continue
		}
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		idx, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		n := len(f)
		const mib = 1024 * 1024
		g := GPU{
			Index:    idx,
			Name:     strings.Join(f[1:n-5], ", "),
			Util:     gpuValue(f[n-5], 1),
			MemUsed:  gpuValue(f[n-4], mib),
			MemTotal: gpuValue(f[n-3], mib),
			Temp:     gpuValue(f[n-2], 1),
			Power:    gpuValue(f[n-1], 1),
		}
		out = append(out, g)
	}
	return out
}

// nextGPUIndex is where AMD and Intel cards start counting: after the
// highest index nvidia-smi gave.
func nextGPUIndex(gpus []GPU) int {
	next := 0
	for _, g := range gpus {
		next = max(next, g.Index+1)
	}
	return next
}

// gpuValue is -1 for "[N/A]", "[Not Supported]" and the like.
func gpuValue(s string, scale float64) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 {
		return -1
	}
	return v * scale
}

// cpuTempDrivers are the kernel drivers that read the CPU's own sensor, in the
// order they are trusted: Intel's coretemp, AMD's k10temp and the out-of-tree
// zenpower, then the SoC sensors of cores that have no package channel.
var cpuTempDrivers = []string{"coretemp", "k10temp", "zenpower", "cpu_thermal", "soc_thermal", "cpu-thermal"}

// packageTemp matches the channels that stand for the whole die rather than
// one core or one board spot: "Package id 0" (coretemp), "Physical id 0" (the
// name older kernels used) and "Tctl"/"Tdie" (k10temp, zenpower).
var packageTemp = regexp.MustCompile(`(?i)^(package id|physical id) [0-9]+$|^(tctl|tdie)$`)

// cpuThermalZones are the /sys/class/thermal types that measure the CPU when
// no hwmon channel does. acpitz is left out: on most boards it reads the
// chipset, not the cores.
var cpuThermalZones = []string{"x86_pkg_temp", "cpu_thermal", "cpu-thermal", "soc_thermal", "soc-thermal"}

// cpuTempLine is one channel of the @@cputemp section: kind|source|label|temp|
// max|crit, the three readings in millidegrees and empty when the sensor has
// no such file.
type cpuTempLine struct {
	Kind   string
	Source string
	Label  string
	Temp   float64
	Max    float64
	Crit   float64
}

// parseCPUTemp reads the @@cputemp section, one line per channel that
// collect.sh or collect.ps1 found, and picks the reading that stands for the
// CPU: a hwmon driver first, its package channel before its hottest core, then
// the kernel's thermal zones, then the ACPI zone Windows may expose. Nothing
// at all leaves CPUTemp nil, and the Monitor then draws no temperature.
func parseCPUTemp(lines []string) *CPUTemp {
	var hwmon, zones, acpi []cpuTempLine
	for _, line := range lines {
		f := strings.Split(line, "|")
		if len(f) < 4 {
			continue
		}
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		milli, ok := millidegrees(f[3])
		if !ok {
			continue
		}
		l := cpuTempLine{Kind: f[0], Source: f[1], Label: f[2], Temp: milli}
		if len(f) > 4 {
			l.Max, _ = millidegrees(f[4])
		}
		if len(f) > 5 {
			l.Crit, _ = millidegrees(f[5])
		}
		switch l.Kind {
		case "hwmon":
			if slices.Contains(cpuTempDrivers, l.Source) {
				hwmon = append(hwmon, l)
			}
		case "thermal":
			if slices.Contains(cpuThermalZones, l.Source) {
				zones = append(zones, l)
			}
		case "wmi":
			// Windows keeps the ACPI thermal zone behind WMI, with no driver
			// to name: whatever the firmware offers is a candidate.
			acpi = append(acpi, l)
		}
	}
	for _, driver := range cpuTempDrivers {
		var mine []cpuTempLine
		for _, l := range hwmon {
			if l.Source == driver {
				mine = append(mine, l)
			}
		}
		if len(mine) == 0 {
			continue
		}
		for _, l := range mine {
			if packageTemp.MatchString(l.Label) {
				return l.temp()
			}
		}
		// No package channel: the hottest core, because a cool core never
		// stands for a hot die.
		if l, ok := hottestTemp(mine); ok {
			return l.temp()
		}
	}
	if l, ok := hottestTemp(zones); ok {
		return l.temp()
	}
	if l, ok := hottestTemp(acpi); ok {
		return l.temp()
	}
	return nil
}

// hottestTemp is the hottest of the channels, and false when there are none.
func hottestTemp(ls []cpuTempLine) (cpuTempLine, bool) {
	var best cpuTempLine
	found := false
	for _, l := range ls {
		if !found || l.Temp > best.Temp {
			best, found = l, true
		}
	}
	return best, found
}

// temp is the channel as the Monitor reads it. A channel the script named
// after its driver has no label of its own.
func (l cpuTempLine) temp() *CPUTemp {
	t := &CPUTemp{Temp: l.Temp, Max: l.Max, Crit: l.Crit, Source: l.Source}
	if l.Label != l.Source {
		t.Label = l.Label
	}
	return t
}

// millidegrees turns a sysfs millidegree reading into °C. Nothing outside
// (0, 200) °C counts as a reading: sysfs prints 0 for a threshold file the
// driver does not implement, and a sensor that lost its chip answers
// nonsense — both must leave the field empty instead of showing -273 or 0.
func millidegrees(s string) (float64, bool) {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	c := v / 1000
	if c <= 0 || c >= 200 {
		return 0, false
	}
	return round1(c), true
}
