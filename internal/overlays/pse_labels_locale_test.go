package overlays

import "testing"

func TestLocalizePlanTranslatesStatusWordsForFrench(t *testing.T) {
	plan := Presentation{
		Labels: []string{"NEW EPISODE", "LEAVING ROW 02 Jan", "PLAYED 4K · HDR", "IMDb 7.8"},
		Layers: []LayerReport{{Key: "status", Labels: []string{"NEW EPISODE"}}},
	}
	got := localizePlan(plan, "fr-FR")
	want := []string{"NOUVEL ÉPISODE", "QUITTE LA RANGÉE 02 Jan", "VU 4K · HDR", "IMDb 7.8"}
	for i := range want {
		if got.Labels[i] != want[i] {
			t.Fatalf("label %d = %q, want %q", i, got.Labels[i], want[i])
		}
	}
	if got.Layers[0].Labels[0] != "NOUVEL ÉPISODE" {
		t.Fatalf("layer = %v", got.Layers[0].Labels)
	}
	if en := localizePlan(plan, "en-US"); en.Labels[0] != "NEW EPISODE" {
		t.Fatalf("english changed: %v", en.Labels)
	}
}
