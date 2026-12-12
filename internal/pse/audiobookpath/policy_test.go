package audiobookpath

import (
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"testing"
)

func TestPathsIndependent(t *testing.T) {
	for _, tc := range []struct {
		values                  map[string]string
		remote, local, download bool
	}{
		{map[string]string{}, true, true, true},
		{map[string]string{"PSE_AUDIOBOOK_DOWNLOADS": "off", "PSE_AUDIOBOOK_LOCAL": "off"}, true, false, false},
		{map[string]string{"PSE_AUDIOBOOK_STREAMING": "off"}, false, true, true},
	} {
		restore := pseenv.Replace(tc.values)
		if PlaybackAllowed("ether.books") != tc.remote || PlaybackAllowed("remix.localbooks.folder") != tc.local || Downloads() != tc.download {
			t.Errorf("unexpected paths for %v", tc.values)
		}
		restore()
	}
}
