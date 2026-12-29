package disk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// S.M.A.R.T. (#704): the health each physical disk reports about itself,
// read with smartctl from smartmontools. Only read: smartctl -a prints
// what the drive keeps and starts no test, and -n standby leaves a
// spun-down disk asleep rather than waking it to ask.

// smartLine lists the physical disks (lsblk's type disk, less RAM disks,
// compressed swap and network block devices that call themselves disks), then prints each
// one's name after a record separator and its smartctl report as JSON.
// Nothing in it comes from the user.
const smartLine = `command -v smartctl >/dev/null 2>&1 || { echo NOSMARTCTL; exit 0; }; ` +
	`for d in $(lsblk -dnpo NAME,TYPE 2>/dev/null | awk '$2=="disk" && $1 !~ /^\/dev\/(zram|ram|nbd)/ {print $1}'); do ` +
	`printf '\036%s\n' "$d"; smartctl -a -j -n standby "$d" 2>/dev/null; done; true`

// SmartAttr is one row of an ATA drive's attribute table, as smartctl -A
// prints it.
type SmartAttr struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Value      int    `json:"value"`
	Worst      int    `json:"worst"`
	Thresh     int    `json:"thresh"`
	Type       string `json:"type"`    // Pre-fail or Old_age
	Updated    string `json:"updated"` // Always or Offline
	WhenFailed string `json:"whenFailed"`
	Raw        string `json:"raw"`
}

// SmartField is one line of an NVMe drive's health log.
type SmartField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// SmartDisk is what one physical disk says about its health.
type SmartDisk struct {
	Device   string `json:"device"`
	Model    string `json:"model,omitempty"`
	Capacity int64  `json:"capacity,omitempty"` // bytes
	// Kind is hdd, ssd (SATA or SAS) or nvme; "" when smartctl did not say.
	Kind string `json:"kind,omitempty"`
	// Passed is the drive's overall self-assessment; nil when it gave none.
	Passed *bool `json:"passed,omitempty"`
	// Temp is in °C; nil when the drive does not report one.
	Temp *int `json:"temp,omitempty"`
	// Asleep is set when the disk was spun down and left so.
	Asleep bool         `json:"asleep,omitempty"`
	Attrs  []SmartAttr  `json:"attrs,omitempty"`
	NVMe   []SmartField `json:"nvme,omitempty"`
	// Error is smartctl's own message when it could not read the disk (a
	// virtual disk has no S.M.A.R.T., for one).
	Error string `json:"error,omitempty"`
}

// Smart is the S.M.A.R.T. report of a server.
type Smart struct {
	// Installed is false when smartctl is missing (smartmontools).
	Installed bool `json:"installed"`
	// NeedsRoot is set when reading the disks needs root Davish does not
	// have; AskSudo when sudo would allow it once given the password.
	NeedsRoot   bool        `json:"needsRoot,omitempty"`
	AskSudo     bool        `json:"askSudo,omitempty"`
	SudoCommand string      `json:"sudoCommand,omitempty"`
	Disks       []SmartDisk `json:"disks"`
}

// smartSudo is what the sudo prompt names: the reading, not a command to
// type.
const smartSudo = "smartctl -a"

// Smart reads every physical disk's S.M.A.R.T. report. Reading a disk
// needs root, so it runs as root when sudo needs no password or the
// session has it, and says so when it cannot.
func (s *Service) Smart(ctx context.Context, serverID string) (Smart, error) {
	res, ok, locked, err := s.measureAsRoot(ctx, serverID, smartLine)
	if err != nil {
		return Smart{}, err
	}
	if !ok {
		// As the user: a root login reads it all, anyone else learns at
		// least whether smartctl is there.
		r, err := s.run.RunLine(ctx, serverID, app, smartLine)
		if err != nil {
			return Smart{}, err
		}
		res = r
	}
	out := parseSmart(res.Stdout)
	if out.Installed && !ok && needsRoot(out.Disks) {
		out.NeedsRoot, out.AskSudo, out.SudoCommand = true, locked, smartSudo
		for i := range out.Disks {
			out.Disks[i].Error = ""
		}
	}
	return out, nil
}

// needsRoot tells a report read without root: every disk refused.
func needsRoot(disks []SmartDisk) bool {
	if len(disks) == 0 {
		return false
	}
	for _, d := range disks {
		if d.Passed != nil || len(d.Attrs) > 0 || len(d.NVMe) > 0 || d.Asleep {
			return false
		}
	}
	return true
}

func parseSmart(out []byte) Smart {
	if bytes.HasPrefix(bytes.TrimSpace(out), []byte("NOSMARTCTL")) {
		return Smart{Disks: []SmartDisk{}}
	}
	r := Smart{Installed: true, Disks: []SmartDisk{}}
	for _, rec := range bytes.Split(out, []byte{0x1e})[1:] {
		dev, body, _ := bytes.Cut(rec, []byte("\n"))
		name := strings.TrimSpace(string(dev))
		if !strings.HasPrefix(name, "/dev/") {
			continue
		}
		r.Disks = append(r.Disks, parseDisk(name, body))
	}
	return r
}

// smartJSON is the part of smartctl -j's report Davish shows.
type smartJSON struct {
	Smartctl struct {
		ExitStatus int `json:"exit_status"`
		Messages   []struct {
			String   string `json:"string"`
			Severity string `json:"severity"`
		} `json:"messages"`
	} `json:"smartctl"`
	Device struct {
		Protocol string `json:"protocol"`
	} `json:"device"`
	ModelName    string `json:"model_name"`
	UserCapacity struct {
		Bytes int64 `json:"bytes"`
	} `json:"user_capacity"`
	NVMeCapacity int64 `json:"nvme_total_capacity"`
	RotationRate *int  `json:"rotation_rate"`
	SmartStatus  *struct {
		Passed bool `json:"passed"`
	} `json:"smart_status"`
	Temperature struct {
		Current *int `json:"current"`
	} `json:"temperature"`
	ATA struct {
		Table []struct {
			ID         int    `json:"id"`
			Name       string `json:"name"`
			Value      int    `json:"value"`
			Worst      int    `json:"worst"`
			Thresh     int    `json:"thresh"`
			WhenFailed string `json:"when_failed"`
			Flags      struct {
				Prefailure    bool `json:"prefailure"`
				UpdatedOnline bool `json:"updated_online"`
			} `json:"flags"`
			Raw struct {
				String string `json:"string"`
			} `json:"raw"`
		} `json:"table"`
	} `json:"ata_smart_attributes"`
	NVMe map[string]json.RawMessage `json:"nvme_smart_health_information_log"`
}

// nvmeFields are the health log's lines, in smartctl's order and words.
var nvmeFields = []struct{ key, name string }{
	{"critical_warning", "Critical Warning"},
	{"temperature", "Temperature"},
	{"available_spare", "Available Spare"},
	{"available_spare_threshold", "Available Spare Threshold"},
	{"percentage_used", "Percentage Used"},
	{"data_units_read", "Data Units Read"},
	{"data_units_written", "Data Units Written"},
	{"host_reads", "Host Read Commands"},
	{"host_writes", "Host Write Commands"},
	{"controller_busy_time", "Controller Busy Time"},
	{"power_cycles", "Power Cycles"},
	{"power_on_hours", "Power On Hours"},
	{"unsafe_shutdowns", "Unsafe Shutdowns"},
	{"media_errors", "Media and Data Integrity Errors"},
	{"num_err_log_entries", "Error Information Log Entries"},
	{"warning_temp_time", "Warning Comp. Temperature Time"},
	{"critical_comp_time", "Critical Comp. Temperature Time"},
}

// smartctl's exit status bit 1: the device could not be opened (no
// permission, or it is in standby with -n standby).
const smartOpenFailed = 1 << 1

func parseDisk(device string, body []byte) SmartDisk {
	d := SmartDisk{Device: device}
	var j smartJSON
	if err := json.Unmarshal(bytes.TrimSpace(body), &j); err != nil {
		d.Error = "smartctl gave no report"
		return d
	}
	d.Model = j.ModelName
	d.Capacity = j.UserCapacity.Bytes
	if d.Capacity == 0 {
		d.Capacity = j.NVMeCapacity
	}
	switch p := strings.ToLower(j.Device.Protocol); {
	case p == "nvme":
		d.Kind = "nvme"
	case j.RotationRate != nil && *j.RotationRate == 0:
		d.Kind = "ssd"
	case j.RotationRate != nil:
		d.Kind = "hdd"
	}
	if j.SmartStatus != nil {
		passed := j.SmartStatus.Passed
		d.Passed = &passed
	}
	d.Temp = j.Temperature.Current
	for _, a := range j.ATA.Table {
		typ, upd := "Old_age", "Offline"
		if a.Flags.Prefailure {
			typ = "Pre-fail"
		}
		if a.Flags.UpdatedOnline {
			upd = "Always"
		}
		when := a.WhenFailed
		if when == "" {
			when = "-"
		}
		d.Attrs = append(d.Attrs, SmartAttr{ID: a.ID, Name: a.Name, Value: a.Value, Worst: a.Worst,
			Thresh: a.Thresh, Type: typ, Updated: upd, WhenFailed: when, Raw: a.Raw.String})
	}
	for _, f := range nvmeFields {
		raw, ok := j.NVMe[f.key]
		if !ok {
			continue
		}
		d.NVMe = append(d.NVMe, SmartField{Name: f.name, Value: nvmeValue(f.key, raw)})
	}
	msg := ""
	for _, m := range j.Smartctl.Messages {
		if m.Severity == "error" || msg == "" {
			msg = m.String
		}
	}
	if j.Smartctl.ExitStatus&smartOpenFailed != 0 && strings.Contains(strings.ToUpper(msg), "STANDBY") {
		d.Asleep = true
		return d
	}
	if d.Passed == nil && len(d.Attrs) == 0 && len(d.NVMe) == 0 {
		if msg == "" {
			msg = "no S.M.A.R.T. report"
		}
		d.Error = firstLine(msg)
	}
	return d
}

// nvmeValue prints a health log value as smartctl does: the data units
// with the bytes they stand for (a unit is 1000 blocks of 512 bytes),
// percentages and temperatures with their sign.
func nvmeValue(key string, raw json.RawMessage) string {
	var n json.Number
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&n); err != nil {
		return strings.Trim(string(raw), `"`)
	}
	switch key {
	case "available_spare", "available_spare_threshold", "percentage_used":
		return n.String() + "%"
	case "temperature":
		return n.String() + " °C"
	case "critical_warning":
		if v, err := n.Int64(); err == nil {
			return fmt.Sprintf("0x%02x", v)
		}
	case "data_units_read", "data_units_written":
		if v, err := n.Int64(); err == nil {
			return n.String() + " [" + humanBytes(v*512000) + "]"
		}
	}
	return n.String()
}

func humanBytes(b int64) string {
	const unit = 1000
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit && exp < 5; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(b)/float64(div), "kMGTPE"[exp])
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}
