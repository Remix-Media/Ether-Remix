package resolver

import (
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

func TestQuickTorrentStageRefusesStreamFusion(t *testing.T) {
	r := remuxTorrent()
	r.IndexerID = core.SFRSearchIndexerID
	if !quickReleaseAllowed("debrid", r) {
		t.Fatal("StreamFusion refusé à l'étage debrid")
	}
	if quickReleaseAllowed("torrent", r) {
		t.Fatal("StreamFusion admis à l'étage torrent natif")
	}
	r.IndexerID = "tracker"
	if !quickReleaseAllowed("torrent", r) {
		t.Fatal("torrent ordinaire refusé")
	}
}
