package sysmon

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// The @@cputemp section is one line per sensor channel, as collect.sh reads
// them from sysfs: kind|source|label|temp|max|crit, in millidegrees.
func TestParseCPUTempCoretemp(t *testing.T) {
	// simserv1 (Intel, bare metal): hwmon1 is coretemp, the package channel
	// first and four cores behind it, every one with its own thresholds.
	lines := []string{
		"hwmon|coretemp|Package id 0|58000|80000|86000",
		"hwmon|coretemp|Core 0|54000|80000|86000",
		"hwmon|coretemp|Core 1|57000|80000|86000",
		"hwmon|coretemp|Core 2|58000|80000|86000",
		"hwmon|coretemp|Core 3|56000|80000|86000",
		// The board's fans are a different hwmon directory with no readings
		// that matter here.
		"hwmon|hp||0||",
		"hwmon|nvme|Composite|41850|||",
	}
	want := &CPUTemp{Temp: 58, Max: 80, Crit: 86, Source: "coretemp", Label: "Package id 0"}
	if got := parseCPUTemp(lines); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v; want %+v", got, want)
	}
}

// packageTemp must win even when a core reads hotter than the package: the
// package is the die, a core is one spot on it.
func TestParseCPUTempPrefersThePackageChannel(t *testing.T) {
	lines := []string{
		"hwmon|coretemp|Core 0|71000|80000|86000",
		"hwmon|coretemp|Package id 0|62000|80000|86000",
	}
	got := parseCPUTemp(lines)
	if got == nil || got.Temp != 62 || got.Label != "Package id 0" {
		t.Errorf("got %+v; want the 62 °C package", got)
	}
}

// Without a package channel the hottest core stands for the CPU; a cool core
// would understate the die.
func TestParseCPUTempHottestChannelWhenNoPackage(t *testing.T) {
	lines := []string{
		"hwmon|coretemp|Core 0|41000||",
		"hwmon|coretemp|Core 1|55000||",
		"hwmon|coretemp|Core 2|48000||",
	}
	got := parseCPUTemp(lines)
	// No max or crit files on this driver: the fields stay empty, never a
	// guess such as 80 or 100.
	want := &CPUTemp{Temp: 55, Source: "coretemp", Label: "Core 1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v; want %+v", got, want)
	}
}

// k10temp (AMD) names the die Tctl and the dies Tdie/TccdN; the package
// channel is Tctl on every kernel that has one.
func TestParseCPUTempK10temp(t *testing.T) {
	lines := []string{
		"hwmon|k10temp|Tctl|61375|90000|95000",
		"hwmon|k10temp|Tdie|58875|||",
		"hwmon|k10temp|Tccd1|55000|||",
	}
	want := &CPUTemp{Temp: 61.4, Max: 90, Crit: 95, Source: "k10temp", Label: "Tctl"}
	if got := parseCPUTemp(lines); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v; want %+v", got, want)
	}
}

// An unlabelled driver (cpu_thermal on ARM) has one channel and no thresholds.
func TestParseCPUTempUnlabelledDriver(t *testing.T) {
	lines := []string{"hwmon|cpu_thermal|cpu_thermal|47250|||"}
	want := &CPUTemp{Temp: 47.3, Source: "cpu_thermal"}
	if got := parseCPUTemp(lines); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v; want %+v", got, want)
	}
}

// No hwmon driver: the kernel's thermal zone still knows the package
// temperature, but it has no thresholds to read.
func TestParseCPUTempThermalZoneWithoutThresholds(t *testing.T) {
	lines := []string{
		"thermal|acpitz||32500||",
		"thermal|x86_pkg_temp||56000||",
	}
	want := &CPUTemp{Temp: 56, Source: "x86_pkg_temp"}
	if got := parseCPUTemp(lines); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v; want %+v", got, want)
	}
}

// Windows: the ACPI thermal zone, in the same shape.
func TestParseCPUTempFromACPI(t *testing.T) {
	got := parseCPUTemp([]string{"wmi|ACPI||47500||"})
	if want := (&CPUTemp{Temp: 47.5, Source: "ACPI"}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v; want %+v", got, want)
	}
}

// A machine with no sensor must be told apart from one reading 0 °C: the
// reading is nil, and nothing fills in a made-up number.
func TestParseCPUTempWithoutSensor(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines []string
	}{
		{"no section at all", nil},
		{"empty section", []string{""}},
		{"only non-CPU drivers", []string{"hwmon|nvme|Composite|41850||", "hwmon|amdgpu|edge|45000|90000|100000"}},
		{"a zone that is not the CPU", []string{"thermal|acpitz||32500||"}},
		{"a channel the driver left at 0", []string{"hwmon|coretemp|Package id 0|0||"}},
		{"a sensor answering nonsense", []string{"hwmon|k10temp|Tctl|400000||"}},
		{"garbage", []string{"nothing useful", "wmi|ACPI||nan||"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseCPUTemp(tc.lines); got != nil {
				t.Errorf("got %+v; want nil (no sensor, not 0 °C)", got)
			}
		})
	}
}

// testdata/cputemp-coretemp.txt is the @@cputemp section of collect.sh on a
// bare-metal Intel box (simserv1): coretemp with a package channel and four
// cores, plus the x86_pkg_temp thermal zone beside it.
func TestParseCPUTempRealCoretempOutput(t *testing.T) {
	f, err := os.Open("testdata/cputemp-coretemp.txt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	sections, err := NewReader(f).sections()
	if err != nil {
		t.Fatal(err)
	}
	got := parseCPUTemp(sections["cputemp"])
	if got == nil {
		t.Fatalf("no reading from %q", sections["cputemp"])
	}
	// The package channel, with the thresholds the driver reports. The
	// temperature itself moves with the load, so only its range is checked.
	if got.Source != "coretemp" || got.Label != "Package id 0" || got.Max != 80 || got.Crit != 86 {
		t.Errorf("got %+v", got)
	}
	if got.Temp < 20 || got.Temp > 100 {
		t.Errorf("package temperature %v °C", got.Temp)
	}
}

// One broken line must not cost the reading of the others.
func TestParseCPUTempSkipsBrokenLines(t *testing.T) {
	lines := []string{
		"hwmon|coretemp",                       // too short
		"hwmon|coretemp|Core 0|",               // no reading
		"hwmon|k10temp|Tctl|really hot|||",     // not a number
		"hwmon|k10temp|Tctl|61250|90000|95000", // the good one
	}
	want := &CPUTemp{Temp: 61.3, Max: 90, Crit: 95, Source: "k10temp", Label: "Tctl"}
	if got := parseCPUTemp(lines); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v; want %+v", got, want)
	}
}

// A snapshot stream carries the section like the others, and a Tick without a
// sensor leaves the JSON field out: older builds read it as missing.
func TestReaderParsesCPUTempSection(t *testing.T) {
	stream := "@@stat\ncpu  10 0 10 80 0 0 0 0 0 0\n" +
		"@@meminfo\nMemTotal: 1000 kB\nMemAvailable: 400 kB\n" +
		"@@loadavg\n0.50 0.40 0.30 1/100 42\n" +
		"@@uptime\n100.00 300.00\n" +
		"@@netdev\nInter-| Receive\n face |bytes\n  eth0: 1 0 0 0 0 0 0 0 2 0 0 0 0 0 0 0\n" +
		"@@df\nFilesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sda1 100 40 60 40% /\n" +
		"@@cputemp\nhwmon|coretemp|Package id 0|58000|80000|86000\nhwmon|coretemp|Core 0|55000|80000|86000\n" +
		"@@end\n"
	snap, err := NewReader(strings.NewReader(stream)).Next()
	if err != nil {
		t.Fatal(err)
	}
	want := &CPUTemp{Temp: 58, Max: 80, Crit: 86, Source: "coretemp", Label: "Package id 0"}
	if !reflect.DeepEqual(snap.CPUTemp, want) {
		t.Fatalf("snapshot cpu temp = %+v; want %+v", snap.CPUTemp, want)
	}
	tick := Rate("s", snap, snap)
	if !reflect.DeepEqual(tick.CPUTemp, want) {
		t.Errorf("tick cpu temp = %+v; want %+v", tick.CPUTemp, want)
	}

	// No sensor: the tick's JSON has no cpuTemp key at all.
	tick.CPUTemp = nil
	b, err := json.Marshal(tick)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "cpuTemp") {
		t.Errorf("json of a tick without a sensor: %s", b)
	}
	// An older build's JSON (no cpuTemp field) still reads.
	var old Tick
	if err := json.Unmarshal([]byte(`{"serverID":"s","cpu":12.5,"cores":[12.5]}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.CPUTemp != nil || old.CPU != 12.5 || len(old.Cores) != 1 {
		t.Errorf("old json = %+v", old)
	}
	// And the reading survives the trip.
	tick.CPUTemp = want
	b, err = json.Marshal(tick)
	if err != nil {
		t.Fatal(err)
	}
	var back Tick
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.CPUTemp, want) {
		t.Errorf("round trip = %+v", back.CPUTemp)
	}
}

// collect.sh reads the same values off a sysfs tree. DAVISH_HWMON and
// DAVISH_THERMAL point it at a fake one, as DAVISH_DRM already does for GPUs.
func TestCollectScriptReadsCPUTemp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("collect.sh needs sh")
	}
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil { //nolint:gosec // fake sysfs
			t.Fatal(err)
		}
	}
	// hwmon0 is the board's fans, hwmon1 the CPU: the driver's own temp1 with
	// thresholds, a second channel without them.
	write("hwmon/hwmon0/name", "hp\n")
	write("hwmon/hwmon0/fan1_input", "900\n")
	write("hwmon/hwmon1/name", "coretemp\n")
	write("hwmon/hwmon1/temp1_label", "Package id 0\n")
	write("hwmon/hwmon1/temp1_input", "58000\n")
	write("hwmon/hwmon1/temp1_max", "80000\n")
	write("hwmon/hwmon1/temp1_crit", "86000\n")
	write("hwmon/hwmon1/temp2_label", "Core 0\n")
	write("hwmon/hwmon1/temp2_input", "55000\n")
	write("thermal/thermal_zone0/type", "x86_pkg_temp\n")
	write("thermal/thermal_zone0/temp", "56000\n")

	script := strings.Replace(collectScript, `sleep "$every"`, "exit 0", 1)
	cmd := exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader(posixVars(1, 30) + script)
	cmd.Env = append(os.Environ(),
		"DAVISH_HWMON="+filepath.Join(root, "hwmon"),
		"DAVISH_THERMAL="+filepath.Join(root, "thermal"),
		"DAVISH_DRM="+filepath.Join(root, "drm"),
	)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	sections, err := NewReader(strings.NewReader(string(out))).sections()
	if err != nil {
		t.Fatal(err)
	}
	got := parseCPUTemp(sections["cputemp"])
	want := &CPUTemp{Temp: 58, Max: 80, Crit: 86, Source: "coretemp", Label: "Package id 0"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v from %q; want %+v", got, sections["cputemp"], want)
	}
	// Both the core without thresholds and the thermal zone are there, with
	// their empty fields kept as empty.
	joined := strings.Join(sections["cputemp"], "\n")
	if !strings.Contains(joined, "hwmon|coretemp|Core 0|55000||") {
		t.Errorf("a channel without thresholds: %q", joined)
	}
	if !strings.Contains(joined, "thermal|x86_pkg_temp||56000||") {
		t.Errorf("the thermal zone: %q", joined)
	}
	// The fan controller reports no temperature and must not appear.
	if strings.Contains(joined, "hwmon|hp") {
		t.Errorf("a driver without temp files: %q", joined)
	}
}

// A tree with neither hwmon nor thermal zones prints an empty section, and the
// snapshot has no temperature rather than a 0.
func TestCollectScriptWithoutAnySensor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("collect.sh needs sh")
	}
	root := t.TempDir()
	script := strings.Replace(collectScript, `sleep "$every"`, "exit 0", 1)
	cmd := exec.Command("sh", "-s")
	cmd.Stdin = strings.NewReader(posixVars(1, 30) + script)
	cmd.Env = append(os.Environ(),
		"DAVISH_HWMON="+filepath.Join(root, "nohwmon"),
		"DAVISH_THERMAL="+filepath.Join(root, "nothermal"),
		"DAVISH_DRM="+filepath.Join(root, "nodrm"),
	)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	sections, err := NewReader(strings.NewReader(string(out))).sections()
	if err != nil {
		t.Fatal(err)
	}
	if lines, ok := sections["cputemp"]; !ok || len(lines) != 0 {
		t.Errorf("cputemp section = %q (present %v); want it present and empty", lines, ok)
	}
	if got := parseCPUTemp(sections["cputemp"]); got != nil {
		t.Errorf("got %+v; want nil", got)
	}
}
