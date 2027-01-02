package music

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontends/plex/model"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

type levelsSource struct {
	Source
	wav    []byte
	opens  atomic.Int32
	viewer atomic.Int64
}

type wavFile struct{ *bytes.Reader }

func (wavFile) Close() error { return nil }

func (s *levelsSource) Stream(ctx context.Context, _ int64, _ string) (Stream, error) {
	s.opens.Add(1)
	s.viewer.Store(core.CatalogViewerID(ctx))
	if !CachedOnly(ctx) || core.IsPlaybackDelivery(ctx) || core.OnDemandStreamsAllowed(ctx) || !core.IsBackgroundAnalysis(ctx) {
		return Stream{}, errors.New("analyse traitée comme une lecture")
	}
	if s.wav == nil {
		return Stream{}, ErrNotFound
	}
	return Stream{Mime: "audio/wav", Open: func() (io.ReadSeekCloser, time.Time, error) {
		return wavFile{bytes.NewReader(s.wav)}, time.Time{}, nil
	}}, nil
}

// loudThenQuiet produit deux secondes à -6 dB crête puis deux secondes à -40.
func loudThenQuiet() []byte {
	const rate = 8000
	var pcm bytes.Buffer
	for i := range 4 * rate {
		amp := 0.5
		if i >= 2*rate {
			amp = 0.01
		}
		_ = binary.Write(&pcm, binary.LittleEndian, int16(32767*amp*math.Sin(2*math.Pi*440*float64(i)/rate)))
	}
	var b bytes.Buffer
	le := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	le(uint32(36 + pcm.Len()))
	b.WriteString("WAVEfmt ")
	le(uint32(16))
	le(uint16(1))
	le(uint16(1))
	le(uint32(rate))
	le(uint32(2 * rate))
	le(uint16(2))
	le(uint16(16))
	b.WriteString("data")
	le(uint32(pcm.Len()))
	b.Write(pcm.Bytes())
	return b.Bytes()
}

func levelsCall(t *testing.T, s *Server, path string, viewer int64) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	p := frontend.PSEMusicPlex{JSON: true, Write: func(w http.ResponseWriter, _ *http.Request, v any) {
		b, err := model.Marshal(v, model.JSON)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(b)
	}}
	rec := httptest.NewRecorder()
	return rec, s.ServePlex(rec, httptest.NewRequest("GET", path, nil), viewer, p)
}

func TestPlexampLevelsAreMeasured(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg absent")
	}
	src := &levelsSource{wav: loudThenQuiet()}
	s := NewServer(Options{Source: src, FFmpeg: func() string { return ffmpeg }})
	path := "/library/streams/" + strconv.FormatInt(psemStreamID(19), 10) + "/levels"
	now := time.Now()
	s.clock = func() time.Time { return now }
	for _, tc := range []struct {
		query string
		n     int
	}{{"4", 4}, {"8", 8}, {"", 128}, {"-1", 128}, {"abc", 128}, {"4097", 4096}} {
		n := tc.n
		rec, ok := levelsCall(t, s, path+"?subsample="+tc.query, 7)
		var doc struct {
			MediaContainer struct {
				Size  int
				Level []struct{ V float64 }
			}
		}
		if !ok || rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &doc) != nil || doc.MediaContainer.Size != n || len(doc.MediaContainer.Level) != n {
			t.Fatalf("subsample=%q : HTTP %d, taille %d", tc.query, rec.Code, doc.MediaContainer.Size)
		}
		for i, l := range doc.MediaContainer.Level {
			want := -9.0 // sinus à 0,5 : -6 dB crête, -9 dB efficaces
			if i >= n/2 {
				want = -43
			}
			if math.Abs(l.V-want) > 1 {
				t.Fatalf("niveau %d/%d = %v, attendu %v", i, n, l.V, want)
			}
		}
	}
	if got := src.opens.Load(); got != 1 || src.viewer.Load() != 7 {
		t.Errorf("%d lectures pour le profil %d", got, src.viewer.Load())
	}
	if rec, _ := levelsCall(t, s, path, 8); rec.Code != 200 || src.opens.Load() != 2 || src.viewer.Load() != 8 {
		t.Fatal("mesure partagée entre spectateurs")
	}
	now = now.Add(24 * time.Hour)
	if rec, _ := levelsCall(t, s, path, 7); rec.Code != 200 || src.opens.Load() != 3 {
		t.Fatal("mesure périmée réutilisée")
	}
}

func TestPlexampLevelsWithoutMeasure(t *testing.T) {
	path := "/library/streams/" + strconv.FormatInt(psemStreamID(19), 10) + "/levels"
	src := &levelsSource{}
	s := NewServer(Options{Source: src, FFmpeg: func() string { return "ffmpeg" }})
	for _, server := range []*Server{s, NewServer(Options{Source: src}), NewServer(Options{FFmpeg: func() string { return "ffmpeg" }})} {
		if rec, ok := levelsCall(t, server, path, 7); !ok || rec.Code != http.StatusNotFound {
			t.Fatalf("mesure impossible : %v %d", ok, rec.Code)
		}
	}
	for _, other := range []string{
		"/library/streams/42/levels",
		"/library/streams/" + psemKey(psemAlbum, 19) + "/levels",
		"/library/streams/" + psemKey(psemTrack, 19) + "/levels",
		"/library/streams/6000000000000000/levels",
		"/library/streams/7000000000000000/levels",
		path + "/x",
	} {
		if _, ok := levelsCall(t, s, other, 7); ok {
			t.Errorf("interception de %s", other)
		}
	}
	if _, ok := levelsCall(t, s, path, 0); ok {
		t.Error("requête anonyme acceptée")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return
	}
	src.wav = []byte("flux illisible")
	if rec, _ := levelsCall(t, s, path, 7); rec.Code != 404 {
		t.Errorf("flux illisible : %d", rec.Code)
	}
	src.wav = loudThenQuiet()
	if rec, _ := levelsCall(t, s, path, 7); rec.Code != 200 {
		t.Errorf("erreur mise en cache : %d", rec.Code)
	}
}

// Un client JavaScript lit les numéros de piste en flottants : ils doivent
// revenir intacts, sinon la mesure porte sur un autre titre.
func TestPlexampStreamIDSurvivesJavaScript(t *testing.T) {
	for _, track := range []int64{1, 3338304321, 3338304341, psemBase - 1} {
		id := psemStreamID(track)
		if int64(float64(id)) != id {
			t.Errorf("%d arrondi", id)
		}
		if got, ok := psemParseStream(strconv.FormatInt(id, 10)); !ok || got != track {
			t.Errorf("piste %d = %d %v", track, got, ok)
		}
	}
}

func TestPlexampAnalysisDoesNotAcquire(t *testing.T) {
	finder := &fakeFinder{}
	r := &DebridResolver{Finder: finder, Account: &fakeAccount{}}
	_, err := r.Resolve(core.WithBackgroundAnalysis(t.Context()), track(1, 1, "Signal"))
	if !errors.Is(err, core.ErrForegroundOnly) || finder.queries.Load() != 0 {
		t.Fatalf("analyse : %v, %d recherches", err, finder.queries.Load())
	}
}

func TestPlexampAnalysisReusesPlaybackLink(t *testing.T) {
	now := time.Now()
	finder := &fakeFinder{}
	account := &fakeAccount{}
	r := &DebridResolver{
		PlaybackOnly: true, Finder: finder, Account: account, Now: func() time.Time { return now },
		links: map[int64]cachedStream{1: {s: Stream{URL: "https://cdn.example/1"}, until: now.Add(time.Minute)}},
	}
	tr := track(1, 1, "Signal")
	ctx := WithCachedOnly(core.WithBackgroundAnalysis(t.Context()))
	denied := func(c context.Context) {
		t.Helper()
		if _, err := r.Resolve(c, tr); !errors.Is(err, core.ErrForegroundOnly) {
			t.Fatalf("accès inattendu au lien de lecture, erreur %v", err)
		}
	}
	denied(t.Context())
	denied(core.WithBackgroundAnalysis(t.Context()))
	for _, key := range []string{"PSE_INDEXER_PASSIVE", "PSE_INDEXER_STAGED"} {
		t.Run(key, func(t *testing.T) {
			defer pseenv.Replace(map[string]string{key: "on"})()
			if _, err := r.Resolve(ctx, tr); !errors.Is(err, core.ErrForegroundOnly) {
				t.Fatalf("mode protégé, erreur %v", err)
			}
		})
	}
	if _, err := r.Resolve(WithSkippedStreams(ctx, "https://cdn.example/1"), tr); !errors.Is(err, ErrNotFound) {
		t.Fatalf("lien écarté par le relais, erreur %v", err)
	}
	if s, err := r.Resolve(ctx, tr); err != nil || s.URL != "https://cdn.example/1" {
		t.Fatalf("lien de lecture indisponible, erreur %v", err)
	}
	now = now.Add(time.Minute)
	denied(ctx)
	if finder.queries.Load() != 0 || len(account.opened) != 0 {
		t.Fatal("acquisition pendant une analyse")
	}
}

func TestPlexampLevelsQueuedDisconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		previous := levelSlots
		defer func() { levelSlots = previous }()
		levelSlots = make(chan struct{}, 1)
		levelSlots <- struct{}{}
		s := NewServer(Options{})
		call := func(ctx context.Context) <-chan error {
			done := make(chan error, 1)
			go func() {
				_, err := s.trackLevels(ctx, 1, 128)
				done <- err
			}()
			synctest.Wait()
			return done
		}
		ctx, cancel := context.WithCancel(t.Context())
		first := call(ctx)
		second := call(t.Context())
		cancel()
		synctest.Wait()
		if err := <-first; !errors.Is(err, context.Canceled) {
			t.Fatalf("premier client, erreur %v", err)
		}
		<-levelSlots
		// Sans source, la mesure elle-même échoue une fois la place libérée.
		if err := <-second; !errors.Is(err, errNoLevels) {
			t.Fatalf("la déconnexion a annulé la mesure partagée, erreur %v", err)
		}
	})
}

func TestPlexampLevelsConcurrent(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg absent")
	}
	wav := loudThenQuiet()
	var calls, running atomic.Int32
	ready := make(chan struct{})
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if running.Add(1) > 2 {
			t.Error("plus de deux analyses simultanées")
		}
		defer running.Add(-1)
		if calls.Add(1) == 2 {
			close(ready)
		}
		select {
		case <-ready:
		case <-r.Context().Done():
			return
		case <-time.After(5 * time.Second):
			t.Error("seconde analyse absente")
			return
		}
		_, _ = w.Write(wav)
	}))
	defer source.Close()
	s := NewServer(Options{Source: failoverSource{rs: Resolvers{fixedResolver{source.URL}}}, Media: source.Client(), FFmpeg: func() string { return ff }})
	ctx, cancel := context.WithTimeout(withMusicViewer(t.Context(), 7), 10*time.Second)
	defer cancel()
	done := make(chan error, 8)
	for i := range cap(done) {
		go func() {
			_, err := s.trackLevels(ctx, int64(1+i%4), 128+i)
			done <- err
		}()
	}
	for range cap(done) {
		if err := <-done; err != nil {
			source.CloseClientConnections()
			t.Fatal(err)
		}
	}
	if calls.Load() != 4 {
		t.Errorf("%d lectures pour quatre pistes", calls.Load())
	}
}

func TestPlexampLevelsRejectIncompleteAudio(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg absent")
	}
	wav := loudThenQuiet()
	var calls atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		switch calls.Add(1) {
		case 1:
			w.Header().Set("Content-Length", strconv.Itoa(len(wav)+10))
		case 2:
			w.WriteHeader(http.StatusPartialContent)
		case 3:
			w.(http.Flusher).Flush()
			_, _ = w.Write(wav)
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}
		_, _ = w.Write(wav)
	}))
	defer source.Close()
	s := NewServer(Options{Source: failoverSource{rs: Resolvers{fixedResolver{source.URL}}}, Media: source.Client(), FFmpeg: func() string { return ff }})
	path := "/library/streams/" + strconv.FormatInt(psemStreamID(19), 10) + "/levels"
	for i, want := range []int{404, 404, 404, 200, 200} {
		if rec, _ := levelsCall(t, s, path, 7); rec.Code != want {
			t.Fatalf("essai %d : HTTP %d, attendu %d", i, rec.Code, want)
		}
	}
	if calls.Load() != 4 {
		t.Errorf("%d appels", calls.Load())
	}
}
