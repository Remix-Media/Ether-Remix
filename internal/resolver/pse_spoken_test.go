package resolver

import (
	"slices"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

// Un addon marque souvent « français »
// une VOSTFR, qui se classait comme une VF et s'affichait « Audio FR ».
func TestSubtitledReleaseIsNotFrenchAudio(t *testing.T) {
	flagged := func(id, name string) core.Release {
		r := rel(id, name, 1700)
		r.Info.Languages = []string{"french"}
		return r
	}
	vostfr := flagged("vostfr", "Exemple.2026.S01E07.SUBFRENCH.1080p.WEB.H264-LUCKY")
	rebuilt := flagged("rebuilt", "Exemple.2026.S01E07.VOSTFR.French.1080p.WEB.H264")
	vf := rel("vf", "Exemple.2026.S01E07.FRENCH.720p.WEB.H264-GRP", 900)
	vf.Info.Languages = []string{"french"}
	menu := func(releases ...core.Release) core.ReleaseVariant {
		t.Helper()
		title := testEpisodeTitle(292741, 1, 7)
		title.ShowTitle, title.Year = "Exemple", 2026
		req := core.ResolveRequest{Title: title, User: &core.User{ID: 1, AudioLanguages: []string{"fr"}}, Client: core.ClientCaps{MaxHeight: 2160, VideoCodecs: []string{"h264", "hevc"}, AudioCodecs: []string{"aac", "ac3", "eac3"}, Containers: []string{"mp4", "mkv"}}}
		svc := New(&fakeIndexer{releases: releases}, fakeHealth{}, store.OpenTest(t), testCfg(), Options{})
		req.Title.Language = "en"
		if _, err := svc.Resolve(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		versions, err := svc.VersionSlots(t.Context(), req, 10, true)
		if err != nil || len(versions) == 0 {
			t.Fatalf("%+v %v", versions, err)
		}
		return versions[0]
	}
	for _, r := range []core.Release{vostfr, rebuilt} {
		got := menu(r)
		if slices.Contains(got.Release.Info.Languages, "french") {
			t.Errorf("%s : son français annoncé", r.Name)
		}
		for _, st := range got.Info.Streams {
			if st.Type == "audio" && st.Language == "fr" {
				t.Errorf("%s : piste française supposée %+v", r.Name, st)
			}
		}
	}
	if !slices.Equal(vostfr.Info.Languages, []string{"french"}) {
		t.Error("la liste reçue de l'addon a été modifiée")
	}
	if got := pseSpokenReleases([]core.Release{vf, vostfr}); !slices.Contains(got[0].Info.Languages, "french") || len(got[1].Info.Languages) != 0 {
		t.Errorf("%v / %v", got[0].Info.Languages, got[1].Info.Languages)
	}
}
