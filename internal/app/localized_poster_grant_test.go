package app

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/discovery"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/identity"
	"github.com/braedonsaunders/ether/internal/overlays"
	"github.com/braedonsaunders/ether/internal/plextv"
)

type studioGrantImageSource func(context.Context, string, int) ([]byte, string, error)

func (f studioGrantImageSource) Get(ctx context.Context, path string, width int) ([]byte, string, error) {
	return f(ctx, path, width)
}

func TestLocalizedPosterGrantSurvivesEviction(t *testing.T) {
	ctx := t.Context()
	a := setupTestAppOwner(t)
	const plexID = 735
	if err := a.users.SyncFriends(ctx, []plextv.Friend{{PlexID: plexID, Username: "localized viewer", AllLibs: true}}); err != nil {
		t.Fatal(err)
	}
	users, err := a.users.Users(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var viewer core.User
	for _, user := range users {
		if user.PlexID == plexID {
			viewer = user
			break
		}
	}
	if viewer.ID == 0 {
		t.Fatal("localized viewer was not created")
	}
	key := core.MovieKey(1234)
	if _, err := a.db.ExecContext(ctx, `INSERT INTO catalog_titles(key,type,title,poster,browsable,released_ts,content_rating)
		VALUES(?,'movie','Grant fixture','/server-poster.jpg',1,978307200,'R')`, key); err != nil {
		t.Fatal(err)
	}
	var input bytes.Buffer
	if err := jpeg.Encode(&input, image.NewRGBA(image.Rect(0, 0, 48, 72)), nil); err != nil {
		t.Fatal(err)
	}
	var paths []string
	studio := overlays.New(a.db, overlays.Options{Images: studioGrantImageSource(func(_ context.Context, path string, _ int) ([]byte, string, error) {
		paths = append(paths, path)
		return input.Bytes(), "image/jpeg", nil
	})})
	settings := overlays.Settings{Enabled: true, Localize: true}
	if err := a.overlays.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if err := studio.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	const localizedPath = "/fr-poster.jpg"
	localize := func(_ context.Context, title *core.Title, _ string) (*core.Title, error) {
		localized := *title
		localized.PosterPath = localizedPath
		return &localized, nil
	}
	features := &discovery.Features{Overlays: studio, Localize: localize}
	source := *a.artwork
	source.Discovery = features.Frontend()
	exp, err := a.newSurfaceExperience("vela", &source)
	if err != nil {
		t.Fatal(err)
	}
	grants, err := identity.NewGrants(a.db, a.users, time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	device := core.Device{ID: "localized-grant", Language: "fr"}
	credential, err := grants.Issue(ctx, viewer.ID, nil, "vela", device)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := identity.NewArtworkImageGrantService(a.db, "vela", grants, func() frontend.Experience { return exp }, &source, time.Minute, nil)
	if err != nil {
		t.Fatal(err)
	}
	signer.SetImageKey([]byte("localized-page-test"))
	sign := func() string {
		t.Helper()
		page, err := signer.SignPage(ctx, frontend.ImagePageRequest{Credential: credential, Device: device, Titles: []core.Title{{Key: key}}})
		if err != nil || len(page) != 1 || len(page[0].Images) != 1 || page[0].Images[0].Secret == "" {
			t.Fatalf("expected a poster grant, got %+v, error=%v", page, err)
		}
		return page[0].Images[0].Secret
	}
	fallback := sign()
	work, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		features.Run(work)
	}()
	t.Cleanup(func() { cancel(); <-done })
	secret := fallback
	for deadline := time.Now().Add(3 * time.Second); secret == fallback && time.Now().Before(deadline); {
		secret = sign()
		time.Sleep(time.Millisecond)
	}
	if secret == fallback {
		t.Fatal("the localized poster never received its own grant")
	}
	serve := func() *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		signer.Serve(rec, httptest.NewRequest(http.MethodGet, "/image", nil), secret)
		return rec
	}
	warm := serve()
	if _, err := jpeg.Decode(bytes.NewReader(warm.Body.Bytes())); warm.Code != http.StatusOK || err != nil {
		t.Fatalf("warm localized poster: status=%d, image=%v", warm.Code, err)
	}

	for _, change := range []string{"eviction", "provider replaced the poster", "viewer lost access"} {
		t.Run(change, func(t *testing.T) {
			reads := 0
			cold := &discovery.Features{Overlays: studio, Localize: func(ctx context.Context, title *core.Title, lang string) (*core.Title, error) {
				reads++
				localized, err := localize(ctx, title, lang)
				switch change {
				case "provider replaced the poster":
					localized.PosterPath = "/replacement.jpg"
				case "viewer lost access":
					denied := viewer
					denied.MaxContentRating = "G"
					if err := a.users.UpdateUser(ctx, denied); err != nil {
						t.Fatal(err)
					}
				}
				return localized, err
			}}
			paths = nil
			source.Discovery = cold.Frontend()
			if change == "eviction" {
				refresh := source.RefreshArtworkAccess
				source.RefreshArtworkAccess = nil
				withoutRecovery := serve()
				source.RefreshArtworkAccess = refresh
				if withoutRecovery.Code != http.StatusNotFound || reads != 0 {
					t.Fatalf("cold control: status=%d, localization reads=%d", withoutRecovery.Code, reads)
				}
			}
			got := serve()
			if reads != 1 {
				t.Fatalf("cold grant read localization %d times, want 1", reads)
			}
			if change == "eviction" {
				if got.Code != http.StatusOK || !bytes.Equal(got.Body.Bytes(), warm.Body.Bytes()) || len(paths) == 0 || paths[0] != localizedPath {
					t.Fatalf("cold poster differs from warm poster: status=%d, paths=%v", got.Code, paths)
				}
			} else if got.Code != http.StatusNotFound || len(paths) != 0 {
				t.Fatalf("no longer authorized for the same poster: status=%d, image paths=%v", got.Code, paths)
			}
		})
	}
}
