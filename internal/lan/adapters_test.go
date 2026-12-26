package lan

import (
	"net"
	"testing"
)

func TestEligibleAdaptersMatchSessionRequirements(t *testing.T) {
	names, err := EligibleAdapters()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		iface, err := net.InterfaceByName(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := localPrefix(iface); err != nil {
			t.Errorf("setup proposed an unusable adapter %q: %v", name, err)
		}
	}
}
