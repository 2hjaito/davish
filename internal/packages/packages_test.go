package packages

import (
	"context"
	"reflect"
	"testing"
)

func TestParseInstalledApt(t *testing.T) {
	out := "ii \tnginx\t1.24.0-2ubuntu7.19\t1347\tsmall, powerful, scalable web/proxy server\n" +
		"rc \told-pkg\t1.0\t10\tremoved, config left\n" +
		"ii \tlibssl3t64\t3.0.13-0ubuntu3.6\t7000\tSecure Sockets Layer toolkit\n"
	got := parseInstalled(Apt, []byte(out))
	want := []Package{
		{Name: "libssl3t64", Version: "3.0.13-0ubuntu3.6", Size: 7000 * 1024, Summary: "Secure Sockets Layer toolkit"},
		{Name: "nginx", Version: "1.24.0-2ubuntu7.19", Size: 1347 * 1024, Summary: "small, powerful, scalable web/proxy server"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestParseInstalledRpmAndApk(t *testing.T) {
	rpm := "openssl\t3.0.7-27.el9\t1792046\tUtilities from the general purpose cryptography library\ngpg-pubkey\tabc-def\t0\tgpg key\n"
	if got := parseInstalled(Dnf, []byte(rpm)); len(got) != 1 || got[0].Name != "openssl" || got[0].Size != 1792046 {
		t.Errorf("rpm = %+v", got)
	}
	apk := "musl-1.2.4-r2\nlibcrypto3-3.1.4-r5\nWARNING: junk\n"
	got := parseInstalled(Apk, []byte(apk))
	if len(got) != 2 || got[0] != (Package{Name: "libcrypto3", Version: "3.1.4-r5"}) || got[1].Name != "musl" {
		t.Errorf("apk = %+v", got)
	}
}

func TestParseUpdatesApt(t *testing.T) {
	out := "Listing...\n" +
		"openssl/noble-updates,noble-security 3.0.13-0ubuntu3.7 amd64 [upgradable from: 3.0.13-0ubuntu3.6]\n" +
		"nginx/noble-updates 1.24.0-2ubuntu7.20 amd64 [upgradable from: 1.24.0-2ubuntu7.19]\n"
	got := parseUpdates(Apt, []byte(out), nil)
	want := []Update{
		{Name: "nginx", Current: "1.24.0-2ubuntu7.19", Available: "1.24.0-2ubuntu7.20"},
		{Name: "openssl", Current: "3.0.13-0ubuntu3.6", Available: "3.0.13-0ubuntu3.7", Security: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestParseUpdatesDnfWithAdvisories(t *testing.T) {
	out := "\nopenssl.x86_64         1:3.0.7-28.el9     baseos\nopenssl-libs.x86_64    1:3.0.7-28.el9     baseos\n" +
		"kernel.x86_64          5.14.0-427.el9     baseos\nObsoleting Packages\n    grub2.noarch  1:2.06  baseos\n"
	ups := parseUpdates(Dnf, []byte(out), map[string]string{"openssl": "1:3.0.7-27.el9"})
	if len(ups) != 3 || ups[1].Name != "openssl" || ups[1].Current != "1:3.0.7-27.el9" {
		t.Fatalf("updates = %+v", ups)
	}
	adv := "ALSA-2024:1234 Important/Sec. openssl-libs-1:3.0.7-28.el9.x86_64\n"
	markSecurity(ups, parseAdvisories([]byte(adv)))
	for _, u := range ups {
		if u.Security != (u.Name == "openssl-libs") {
			t.Errorf("%s security = %v", u.Name, u.Security)
		}
	}
}

func TestParseUpdatesApk(t *testing.T) {
	got := parseUpdates(Apk, []byte("libcrypto3-3.1.4-r5 < 3.1.4-r6\nmusl-1.2.4-r2 = 1.2.4-r2\n"), nil)
	if len(got) != 1 || got[0] != (Update{Name: "libcrypto3", Current: "3.1.4-r5", Available: "3.1.4-r6"}) {
		t.Errorf("got %+v", got)
	}
}

// zypperUpdates is what zypper list-updates printed on openSUSE Leap 16.0,
// after a warning a repository with stale metadata prints on stdout.
const zypperUpdates = "Warning: Repository 'Main Update Repository' metadata expired since 2026-10-13 22:33:04 UTC.\n\n" +
	"S  | Repository      | Name                       | Current Version    | Available Version       | Arch\n" +
	"---+-----------------+----------------------------+--------------------+-------------------------+--------\n" +
	"v  | repo-oss (16.0) | patterns-base-fips         | 20241218-lp160.5.1 | 20241218+leap-lp160.1.1 | aarch64\n" +
	"v  | repo-oss (16.0) | patterns-base-minimal_base | 20241218-lp160.5.1 | 20241218+leap-lp160.1.1 | aarch64\n"

func TestParseUpdatesZypper(t *testing.T) {
	got := parseUpdates(Zypper, []byte(zypperUpdates), nil)
	want := []Update{
		{Name: "patterns-base-fips", Current: "20241218-lp160.5.1", Available: "20241218+leap-lp160.1.1"},
		{Name: "patterns-base-minimal_base", Current: "20241218-lp160.5.1", Available: "20241218+leap-lp160.1.1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	if got := parseUpdates(Zypper, []byte("No updates found.\n"), nil); len(got) != 0 {
		t.Errorf("no updates = %+v", got)
	}
	// The same table drawn with box-drawing characters.
	box := "S  │ Repository         │ Name    │ Current Version │ Available Version │ Arch\n" +
		"───┼────────────────────┼─────────┼─────────────────┼───────────────────┼───────\n" +
		"v  │ repo-oss-update    │ curl    │ 8.11.1-1.1      │ 8.12.0-1.1        │ x86_64\n"
	want = []Update{{Name: "curl", Current: "8.11.1-1.1", Available: "8.12.0-1.1"}}
	if got := parseUpdates(Zypper, []byte(box), nil); !reflect.DeepEqual(got, want) {
		t.Errorf("box drawing = %+v", got)
	}
}

func TestInventoryZypper(t *testing.T) {
	rpm := "openSUSE-build-key\t1.0-68.1\t9467\tThe public gpg keys for rpm package signature verification\n" +
		"gpg-pubkey\t29b700a4-6a17fa38\t0\topenSUSE Project Signing Key <opensuse@opensuse.org> public key\n"
	lu := "S  | Repository                 | Name               | Current Version | Available Version | Arch\n" +
		"---+----------------------------+--------------------+-----------------+-------------------+--------\n" +
		"v  | openSUSE-Tumbleweed-Update | openSUSE-build-key | 1.0-68.1        | 1.0-69.1          | aarch64\n"
	run := &fakeRunner{outs: []string{"zypper\n", rpm, lu}}
	inv, err := New(run, nil).Inventory(context.Background(), "srv")
	if err != nil {
		t.Fatal(err)
	}
	want := Inventory{
		Manager:   Zypper,
		Installed: []Package{{Name: "openSUSE-build-key", Version: "1.0-68.1", Size: 9467, Summary: "The public gpg keys for rpm package signature verification"}},
		Updates:   []Update{{Name: "openSUSE-build-key", Current: "1.0-68.1", Available: "1.0-69.1"}},
	}
	if !reflect.DeepEqual(inv, want) || run.calls != 3 {
		t.Errorf("inventory = %+v after %d commands", inv, run.calls)
	}
}

// A rolling openSUSE reads like zypper but is upgraded with dist-upgrade.
func TestInventoryZypperOnTumbleweed(t *testing.T) {
	lu := "v  | openSUSE-Tumbleweed-Oss | curl | 8.10.1-1.1 | 8.11.0-1.1 | x86_64\n"
	run := &fakeRunner{outs: []string{"zypper\nID=\"opensuse-tumbleweed\"\n", "curl\t8.10.1-1.1\t512\tA tool\n", lu}}
	inv, err := New(run, nil).Inventory(context.Background(), "srv")
	if err != nil {
		t.Fatal(err)
	}
	if inv.Manager != ZypperDup || len(inv.Installed) != 1 || len(inv.Updates) != 1 || run.calls != 3 {
		t.Errorf("inventory = %+v after %d commands", inv, run.calls)
	}
}

func TestDetectLogin(t *testing.T) {
	tests := []struct {
		out, manager string
		root         bool
	}{
		{"apt-get\nID=debian\nUID=0\n", Apt, true},
		{"apt-get\nID=debian\nUID=1000\n", Apt, false},
		{"zypper\nID=\"opensuse-tumbleweed\"\nUID=0\n", ZypperDup, true},
		{"UID=0\n", "", true},
		// No id: keep sudo.
		{"apk\nID=alpine\nUID=\n", Apk, false},
	}
	for _, tt := range tests {
		m, root, err := New(&fakeRunner{outs: []string{tt.out}}, nil).DetectLogin(context.Background(), "srv")
		if err != nil || m != tt.manager || root != tt.root {
			t.Errorf("%q = %q, %v, %v; want %q, %v", tt.out, m, root, err, tt.manager, tt.root)
		}
	}
}

func TestParseDetect(t *testing.T) {
	tests := map[string]string{
		"apt-get\nID=ubuntu\n":                 Apt,
		"zypper\nID=\"opensuse-leap\"\n":       Zypper,
		"zypper\nID=\"sles\"\n":                Zypper,
		"zypper\nID=\"opensuse-tumbleweed\"\n": ZypperDup,
		"zypper\nID=opensuse-slowroll\n":       ZypperDup,
		"zypper\n":                             Zypper,
		"dnf\nID=\"opensuse-tumbleweed\"\n":    Dnf,
		"ID=\"opensuse-tumbleweed\"\n":         "",
		"":                                     "",
		"zypper\nVERSION_ID=\"20261201\"\nID=\"opensuse-tumbleweed\"\n": ZypperDup,
	}
	for out, want := range tests {
		if got := parseDetect([]byte(out)); got != want {
			t.Errorf("parseDetect(%q) = %q, want %q", out, got, want)
		}
	}
}

func TestParseListsAge(t *testing.T) {
	if got := parseListsAge([]byte("1761600000\n1761596400\n")); got != 3600 {
		t.Errorf("age = %d", got)
	}
	if got := parseListsAge([]byte("1761600000\n")); got != -1 {
		t.Errorf("never fetched = %d", got)
	}
}

// A login that is already root takes no sudo — and a minimal image has none
// installed, so typing it fails before the package manager is reached.
func TestPlanActionAsRoot(t *testing.T) {
	tests := []struct {
		m, op string
		names []string
		want  string
	}{
		{Apt, OpRefresh, nil, "apt-get update"},
		{Apt, OpUpgrade, []string{"linux-image-amd64"}, "apt-get install --only-upgrade linux-image-amd64"},
		{Apt, OpUpgradeAll, nil, "apt-get update && apt-get upgrade --with-new-pkgs"},
		{Apt, OpInstall, []string{"g++"}, "apt-get install g++"},
		{Dnf, OpInstall, []string{"httpd"}, "dnf install httpd"},
		{Apk, OpUpgrade, []string{"musl"}, "apk add -u musl"},
		{Zypper, OpRemove, []string{"nginx"}, "zypper remove nginx"},
	}
	for _, tt := range tests {
		got, err := PlanAction(tt.m, tt.op, tt.names, true)
		if err != nil {
			t.Fatalf("%s %s %v: %v", tt.m, tt.op, tt.names, err)
		}
		if got != tt.want {
			t.Errorf("%s %s %v = %q; want %q", tt.m, tt.op, tt.names, got, tt.want)
		}
	}
}

func TestPlanAction(t *testing.T) {
	tests := []struct {
		m, op string
		names []string
		want  string
	}{
		{Apt, OpUpgrade, []string{"nginx"}, "sudo apt-get install --only-upgrade nginx"},
		{Apt, OpUpgradeSecurity, []string{"openssl", "libssl3t64"}, "sudo apt-get install --only-upgrade openssl libssl3t64"},
		{Apt, OpUpgradeAll, nil, "sudo apt-get update && sudo apt-get upgrade --with-new-pkgs"},
		{Apt, OpInstall, []string{"g++"}, "sudo apt-get install g++"},
		{Dnf, OpUpgradeSecurity, nil, "sudo dnf upgrade --security"},
		{Yum, OpRemove, []string{"httpd"}, "sudo yum remove httpd"},
		{Apk, OpUpgrade, []string{"musl"}, "sudo apk add -u musl"},
		{Apk, OpRefresh, nil, "sudo apk update"},
		{Zypper, OpInstall, []string{"nginx"}, "sudo zypper install nginx"},
		{Zypper, OpRemove, []string{"nginx"}, "sudo zypper remove nginx"},
		{Zypper, OpUpgrade, []string{"curl", "libcurl4"}, "sudo zypper update curl libcurl4"},
		{Zypper, OpUpgradeAll, nil, "sudo zypper refresh && sudo zypper update"},
		{Zypper, OpUpgradeSecurity, nil, "sudo zypper patch --category security"},
		{Zypper, OpRefresh, nil, "sudo zypper refresh"},
		{ZypperDup, OpUpgradeAll, nil, "sudo zypper refresh && sudo zypper dist-upgrade"},
		{ZypperDup, OpUpgrade, []string{"curl"}, "sudo zypper update curl"},
		{ZypperDup, OpInstall, []string{"nginx"}, "sudo zypper install nginx"},
		{ZypperDup, OpRefresh, nil, "sudo zypper refresh"},
	}
	for _, tt := range tests {
		got, err := PlanAction(tt.m, tt.op, tt.names, false)
		if err != nil || got != tt.want {
			t.Errorf("%s %s %v = %q, %v; want %q", tt.m, tt.op, tt.names, got, err, tt.want)
		}
	}
	for _, bad := range []struct {
		m, op string
		names []string
	}{
		{Apt, OpInstall, nil},
		{Apt, OpUpgradeAll, []string{"x"}},
		{Zypper, OpInstall, nil},
		{Zypper, OpUpgradeSecurity, []string{"openssl"}},
		// Tumbleweed has no patches to apply.
		{ZypperDup, OpUpgradeSecurity, nil},
		{Apt, OpInstall, []string{"-y"}},
		{Apt, OpInstall, []string{"a;rm"}},
		{"pacman", OpInstall, []string{"x"}},
	} {
		if got, err := PlanAction(bad.m, bad.op, bad.names, false); err == nil {
			t.Errorf("%s %s %v planned %q", bad.m, bad.op, bad.names, got)
		}
	}
}
