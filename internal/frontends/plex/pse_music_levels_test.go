package plex

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/pse/music"
	"github.com/braedonsaunders/ether/internal/store"
)

type plexampSource struct {
	music.Source
	file  string
	last  atomic.Int64
	opens atomic.Int32
}

func (s *plexampSource) Track(_ context.Context, id int64) (music.Track, error) {
	return music.Track{ID: id, Title: "Signal", Container: "flac"}, nil
}

func (s *plexampSource) Stream(_ context.Context, id int64, _ string) (music.Stream, error) {
	s.last.Store(id)
	s.opens.Add(1)
	return music.Stream{Mime: "audio/flac", File: s.file}, nil
}

// Rejouer le parcours de Plexamp sous Windows via le routeur et les deux
// sérialiseurs Plex. Le décodage JSON en float64 reproduit l'arrondi du client.
func TestPlexampWindowsLevels(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg absent")
	}
	src := &plexampSource{file: filepath.Join(t.TempDir(), "signal.flac")}
	const signal = "aevalsrc='if(lt(t,1),0.5,0.01)*sin(2*PI*440*t)':s=8000:d=2"
	if out, e := exec.CommandContext(t.Context(), ff, "-v", "error", "-f", "lavfi", "-i", signal, src.file).CombinedOutput(); e != nil {
		t.Fatalf("signal : %v %s", e, out)
	}
	srv := music.NewServer(music.Options{Source: src, Library: music.NewLibrary(store.OpenTest(t)), FFmpeg: func() string { return ff }})
	frontend.SetPSEMusic(srv)
	t.Cleanup(func() { frontend.SetPSEMusic(nil) })
	f := newFixture()
	defer f.srv.Close()
	for _, track := range []int64{3338304321, 3338304341} {
		key := strconv.FormatInt(52_000_000_000_000_000+track, 10)
		mc := decodeJSON(t, f.get(t, "/library/metadata/"+key, jsonAccept...))
		md := mc["Metadata"].([]any)[0].(map[string]any)
		media := md["Media"].([]any)[0].(map[string]any)
		part := media["Part"].([]any)[0].(map[string]any)
		stream := part["Stream"].([]any)[0].(map[string]any)
		id := stream["id"].(float64)
		if md["ratingKey"] != key || id >= 1<<53 || int64(id)%1_000_000_000_000_000 != track {
			t.Fatalf("piste %d : %v", track, md)
		}
		path := fmt.Sprintf("/library/streams/%.0f/levels", id)
		rec := f.get(t, path+"?subsample=4", "Accept", "application/json", "X-Plex-Product", "Plexamp", "X-Plex-Platform", "Windows")
		if rec.Code != http.StatusOK || src.last.Load() != track {
			t.Fatalf("%s : HTTP %d, piste %d", path, rec.Code, src.last.Load())
		}
		response := decodeJSON(t, rec)
		levels, ok := response["Level"].([]any)
		if !ok || len(levels) != 4 || response["size"] != float64(4) {
			t.Fatalf("niveaux : %v", response)
		}
		for i, want := range []float64{-9, -9, -43, -43} {
			got := levels[i].(map[string]any)["v"].(float64)
			if math.Abs(got-want) > 0.2 {
				t.Errorf("niveau %d : %v, attendu %v", i, got, want)
			}
		}
		xml := f.get(t, path+"?subsample=2", "Accept", "application/xml")
		if xml.Code != http.StatusOK || strings.Count(xml.Body.String(), "<Level ") != 2 || !strings.Contains(xml.Body.String(), `v="-9.0"`) || !strings.Contains(xml.Body.String(), `v="-43.0"`) {
			t.Fatalf("XML : %s", xml.Body)
		}
	}
	if got := src.opens.Load(); got != 2 {
		t.Errorf("%d lectures pour deux pistes", got)
	}
	if got := f.get(t, "/library/streams/42/levels", jsonAccept...).Code; got != 404 {
		t.Errorf("flux hors musique : %d", got)
	}
}
