package app

import (
	"encoding/json"
	"testing"

	"github.com/braedonsaunders/ether/internal/localmedia/identify"
	"github.com/braedonsaunders/ether/internal/plugins"
)

func TestRemixPluginListingPartsAndFormats(t *testing.T) {
	paths := []string{"Film (1999) cd1.mkv", "Film (1999) cd2.mkv", "Another (2001).iso", "Elsewhere (2022).strm", "Other (1999).mkv"}
	var files []plugins.ListedMediaFile
	for _, p := range paths {
		files = append(files, plugins.ListedMediaFile{Path: p, Size: 1 << 30})
	}
	result, err := new(App).identifyPluginListing(t.Context(), "", files, paths[1:4])
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var got []identify.Proposal
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{paths[0]: true, paths[2]: true, paths[3]: true}
	for _, p := range got {
		if !want[p.RelPath] || p.CompanionsOnly || (p.RelPath == paths[0] && len(p.Parts) != 2) {
			t.Fatalf("proposition %s : %+v", p.RelPath, p)
		}
		delete(want, p.RelPath)
	}
	if len(want) != 0 {
		t.Fatalf("propositions manquantes : %v", want)
	}
}
