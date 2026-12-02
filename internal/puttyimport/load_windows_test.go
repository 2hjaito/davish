package puttyimport

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

// TestLoadReadsTheRegistry writes sessions the way PuTTY does, under a key
// of its own in the current user's registry, and removes it afterwards.
func TestLoadReadsTheRegistry(t *testing.T) {
	const root = `Software\DavishTest\PuTTY\Sessions`
	t.Cleanup(func() {
		for _, k := range []string{root + `\prod%20web`, root + `\switch`, root, `Software\DavishTest\PuTTY`, `Software\DavishTest`} {
			_ = registry.DeleteKey(registry.CURRENT_USER, k)
		}
	})
	write := func(name string, set func(k registry.Key)) {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, root+`\`+name, registry.ALL_ACCESS)
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close() //nolint:errcheck // test
		set(k)
	}
	write("prod%20web", func(k registry.Key) {
		_ = k.SetStringValue("Protocol", "ssh")
		_ = k.SetStringValue("HostName", "web.dangth.dev")
		_ = k.SetStringValue("UserName", "deploy")
		_ = k.SetDWordValue("PortNumber", 2222)
		_ = k.SetDWordValue("ProxyMethod", 0)
		_ = k.SetStringValue("ProxyPassword", "never-read")
	})
	write("switch", func(k registry.Key) {
		_ = k.SetStringValue("Protocol", "telnet")
		_ = k.SetStringValue("HostName", "10.0.0.2")
	})
	got, err := loadKey(registry.CURRENT_USER, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sessions) != 1 || got.Sessions[0].Name != "prod web" || got.Sessions[0].Port != 2222 ||
		got.Sessions[0].User != "deploy" || len(got.Sessions[0].Notes) != 0 {
		t.Errorf("sessions = %+v", got.Sessions)
	}
	if len(got.Skipped) != 1 || got.Skipped[0].Reason != SkipProtocol {
		t.Errorf("skipped = %+v", got.Skipped)
	}
}

func TestLoadWithoutPuTTY(t *testing.T) {
	got, err := loadKey(registry.CURRENT_USER, `Software\DavishTest\Nothing\Here`)
	if err != nil || len(got.Sessions) != 0 || got.Sessions == nil {
		t.Errorf("got %+v, %v; want empty and no error", got, err)
	}
}
