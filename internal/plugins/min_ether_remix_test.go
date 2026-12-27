package plugins

import (
	"errors"
	"testing"

	"github.com/braedonsaunders/ether/internal/updater"
)

// A plugin's minimum Ether version is compared with the integrated Ether
// release, not with the Remix build number.
func TestCheckMinEtherUsesIntegratedRelease(t *testing.T) {
	old := updater.Version
	updater.Version = "0.2.37-remix.251.3"
	t.Cleanup(func() { updater.Version = old })

	for _, minimum := range []string{"", "0.3.35", integratedEther()} {
		if err := CheckMinEther(minimum); err != nil {
			t.Errorf("CheckMinEther(%q) = %v", minimum, err)
		}
	}
	for _, minimum := range []string{"99.0.0", "not-a-version"} {
		var versionErr *EtherVersionError
		if err := CheckMinEther(minimum); !errors.As(err, &versionErr) {
			t.Errorf("CheckMinEther(%q) = %v, want EtherVersionError", minimum, err)
		}
	}
}
