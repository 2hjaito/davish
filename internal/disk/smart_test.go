package disk

import (
	"context"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/audit"
)

const ataJSON = `{"smartctl":{"exit_status":0},"device":{"name":"/dev/sda","protocol":"ATA"},
"model_name":"WDC WD40EFRX-68N32N0","user_capacity":{"bytes":4000787030016},"rotation_rate":5400,
"smart_status":{"passed":true},"temperature":{"current":34},
"ata_smart_attributes":{"table":[
{"id":5,"name":"Reallocated_Sector_Ct","value":200,"worst":200,"thresh":140,"when_failed":"","flags":{"prefailure":true,"updated_online":true},"raw":{"value":0,"string":"0"}},
{"id":9,"name":"Power_On_Hours","value":61,"worst":61,"thresh":0,"when_failed":"","flags":{"prefailure":false,"updated_online":true},"raw":{"value":28734,"string":"28734"}},
{"id":200,"name":"Multi_Zone_Error_Rate","value":200,"worst":200,"thresh":0,"when_failed":"","flags":{"prefailure":false,"updated_online":false},"raw":{"value":0,"string":"0"}}]}}`

const nvmeJSON = `{"smartctl":{"exit_status":0},"device":{"name":"/dev/nvme0n1","protocol":"NVMe"},
"model_name":"Samsung SSD 980 PRO 1TB","nvme_total_capacity":1000204886016,
"smart_status":{"passed":false},"temperature":{"current":48},
"nvme_smart_health_information_log":{"critical_warning":4,"temperature":48,"available_spare":100,
"available_spare_threshold":10,"percentage_used":3,"data_units_read":12345678,"data_units_written":9876543,
"power_on_hours":5021,"unsafe_shutdowns":12,"media_errors":0}}`

const standbyJSON = `{"smartctl":{"exit_status":2,"messages":[{"string":"Device is in STANDBY mode, exit(2)","severity":"information"}]},
"device":{"name":"/dev/sdb","protocol":"ATA"}}`

const virtualJSON = `{"smartctl":{"exit_status":1,"messages":[{"string":"/dev/vda: Unable to detect device type","severity":"error"}]}}`

func report(parts ...string) []byte {
	var b strings.Builder
	for i := 0; i+1 < len(parts); i += 2 {
		b.WriteString("\x1e" + parts[i] + "\n" + parts[i+1] + "\n")
	}
	return []byte(b.String())
}

func TestParseSmartATA(t *testing.T) {
	r := parseSmart(report("/dev/sda", ataJSON))
	if !r.Installed || len(r.Disks) != 1 {
		t.Fatalf("report = %+v", r)
	}
	d := r.Disks[0]
	if d.Device != "/dev/sda" || d.Model != "WDC WD40EFRX-68N32N0" || d.Capacity != 4000787030016 || d.Kind != "hdd" {
		t.Errorf("disk = %+v", d)
	}
	if d.Passed == nil || !*d.Passed || d.Temp == nil || *d.Temp != 34 || d.Error != "" {
		t.Errorf("health = %v temp = %v err = %q", d.Passed, d.Temp, d.Error)
	}
	want := []SmartAttr{
		{5, "Reallocated_Sector_Ct", 200, 200, 140, "Pre-fail", "Always", "-", "0"},
		{9, "Power_On_Hours", 61, 61, 0, "Old_age", "Always", "-", "28734"},
		{200, "Multi_Zone_Error_Rate", 200, 200, 0, "Old_age", "Offline", "-", "0"},
	}
	if len(d.Attrs) != len(want) {
		t.Fatalf("attrs = %+v", d.Attrs)
	}
	for i := range want {
		if d.Attrs[i] != want[i] {
			t.Errorf("attr %d = %+v; want %+v", i, d.Attrs[i], want[i])
		}
	}
}

func TestParseSmartNVMe(t *testing.T) {
	d := parseSmart(report("/dev/nvme0n1", nvmeJSON)).Disks[0]
	if d.Kind != "nvme" || d.Capacity != 1000204886016 || d.Passed == nil || *d.Passed {
		t.Errorf("disk = %+v", d)
	}
	got := map[string]string{}
	var order []string
	for _, f := range d.NVMe {
		got[f.Name] = f.Value
		order = append(order, f.Name)
	}
	for name, v := range map[string]string{
		"Critical Warning":                "0x04",
		"Temperature":                     "48 °C",
		"Available Spare":                 "100%",
		"Percentage Used":                 "3%",
		"Data Units Read":                 "12345678 [6.32 TB]",
		"Power On Hours":                  "5021",
		"Media and Data Integrity Errors": "0",
	} {
		if got[name] != v {
			t.Errorf("%s = %q; want %q", name, got[name], v)
		}
	}
	// smartctl's order, not the JSON's.
	if order[0] != "Critical Warning" || order[1] != "Temperature" {
		t.Errorf("order = %v", order)
	}
}

func TestParseSmartAsleepAndVirtual(t *testing.T) {
	r := parseSmart(report("/dev/sdb", standbyJSON, "/dev/vda", virtualJSON))
	if !r.Disks[0].Asleep || r.Disks[0].Error != "" {
		t.Errorf("asleep disk = %+v", r.Disks[0])
	}
	if r.Disks[1].Error != "/dev/vda: Unable to detect device type" {
		t.Errorf("virtual disk = %+v", r.Disks[1])
	}
	if r.Disks[0].Passed != nil || r.Disks[1].Passed != nil {
		t.Error("a disk with no report claims a health")
	}
}

func TestParseSmartMissingAndBroken(t *testing.T) {
	if r := parseSmart([]byte("NOSMARTCTL\n")); r.Installed || r.Disks == nil {
		t.Errorf("no smartctl = %+v", r)
	}
	r := parseSmart(report("/dev/sdc", "not json", "garbage", ataJSON))
	if len(r.Disks) != 1 || r.Disks[0].Error == "" {
		t.Errorf("broken = %+v", r.Disks)
	}
}

type smartRun struct {
	out   string
	lines []string
}

func (r *smartRun) RunLine(_ context.Context, _, _, line string) (audit.Result, error) {
	r.lines = append(r.lines, line)
	return audit.Result{Stdout: []byte(r.out)}, nil
}

type smartRoot struct {
	out string
	err error
}

func (r smartRoot) Run(context.Context, string, string, string, []byte) (audit.Result, error) {
	return audit.Result{Stdout: []byte(r.out)}, r.err
}

func TestSmartAsRoot(t *testing.T) {
	run := &smartRun{}
	s := New(run, nil)
	s.UseRoot(smartRoot{out: string(report("/dev/sda", ataJSON))})
	r, err := s.Smart(context.Background(), "srv")
	if err != nil || r.NeedsRoot || len(r.Disks) != 1 || len(run.lines) != 0 {
		t.Errorf("as root: %+v %v, ran as user %v", r, err, run.lines)
	}
}

// Without root every disk refuses: the report says it needs root and
// offers the prompt when sudo wants a password, without smartctl's
// "permission denied" on every row.
func TestSmartNeedsRoot(t *testing.T) {
	denied := `{"smartctl":{"exit_status":2,"messages":[{"string":"Smartctl open device: /dev/sda failed: Permission denied","severity":"error"}]}}`
	run := &smartRun{out: string(report("/dev/sda", denied))}
	s := New(run, nil)
	s.UseRoot(smartRoot{err: apperr.New(apperr.SudoPasswordRequired, "x")})
	r, err := s.Smart(context.Background(), "srv")
	if err != nil {
		t.Fatal(err)
	}
	if !r.NeedsRoot || !r.AskSudo || r.SudoCommand == "" || r.Disks[0].Error != "" {
		t.Errorf("report = %+v", r)
	}
}

// The line only reads: no self-test, no setting changed, nothing written.
func TestSmartLineOnlyReads(t *testing.T) {
	if n := strings.Count(smartLine, ">"); n != strings.Count(smartLine, ">/dev/null")+strings.Count(smartLine, ">&1") {
		t.Errorf("smartLine writes somewhere: %d redirections, not all to /dev/null", n)
	}
	for _, bad := range []string{" -t ", " -s ", " -S ", " -o ", "--set", "--test", " -X", "rm ", "dd "} {
		if strings.Contains(smartLine, bad) {
			t.Errorf("smartLine holds %q", bad)
		}
	}
	if !strings.Contains(smartLine, "-n standby") {
		t.Error("smartLine wakes sleeping disks")
	}
}
