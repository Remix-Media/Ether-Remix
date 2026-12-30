package service

import (
	"context"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/catalog"
	"github.com/braedonsaunders/ether/internal/config"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/experience"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/store"
)

// An episode has no logo of its own. TMDB gives none for a series without one
// in the catalogue's language, so the stored series logo is often empty while
// its localized one is known.
func TestEpisodeShowsItsSeriesLocalizedLogo(t *testing.T) {
	show, episode, season := core.ShowKey(1), core.EpisodeKey(1, 1, 1), core.SeasonKey(1, 1)
	viewer := &core.User{ID: 1, IsOwner: true}
	for _, c := range []struct {
		name, stored, localized string
		known                   bool
		manual                  int
		want                    string
	}{
		{"no stored logo", "", "/origine.png", true, 0, "/origine.png"},
		{"a stored Canadian logo is replaced", "/quebec.png", "/origine.png", true, 0, "/origine.png"},
		{"and dropped when nothing else exists", "/quebec.png", "", true, 0, ""},
		{"not localized yet", "/stored.png", "", false, 0, "/stored.png"},
		{"a logo chosen by hand stays", "/main.png", "/origine.png", true, core.ManualLogo, "/main.png"},
	} {
		for _, item := range []core.Title{
			{Key: episode, Type: core.TypeEpisode, ShowKey: show, Released: time.Unix(1, 0)},
			{Key: season, Type: core.TypeSeason, Released: time.Unix(1, 0)},
		} {
			catalog := storedArtwork{
				show:     {Key: show, Type: core.TypeShow, LogoPath: c.stored, ManualArtwork: c.manual, Released: time.Unix(1, 0)},
				item.Key: item,
			}
			source := Source{Catalog: catalog, Visibility: experience.Visibility{Policy: &artworkPolicy{viewer: viewer}}, Discovery: &frontend.DiscoveryFeatures{
				LocalizedLogoFn: func(_ context.Context, title *core.Title, lang string) (string, bool) {
					if title.Key != show || lang != "fr-FR" {
						t.Fatalf("logo asked for %d in %q", title.Key, lang)
					}
					return c.localized, c.known
				},
			}}
			ctx := frontend.WithArtworkKinds(context.Background(), map[string]bool{frontend.ImageLogo: true})
			entries, _, err := source.entries(ctx, frontend.ArtworkRequest{Viewer: viewer, Item: item.Key, Device: core.Device{Language: "fr-FR"}})
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			for _, e := range entries {
				if e.image.Kind != frontend.ImageLogo {
					continue
				}
				if got = e.remotePath; got == "" {
					got, _, _ = source.ArtPath(ctx, frontend.ArtworkRequest{Viewer: viewer, Item: item.Key}, "logo")
				}
			}
			if got != c.want {
				t.Errorf("%s (%s): got %q, want %q", c.name, item.Type, got, c.want)
			}
		}
	}
}

// A series whose only logo is refused for the viewer (a Canadian one in France)
// shows its title instead, not the refused logo from the store or the variants.
func TestRefusedLogoDoesNotComeBack(t *testing.T) {
	show := core.ShowKey(1)
	viewer := &core.User{ID: 1, IsOwner: true}
	catalog := storedArtwork{show: {Key: show, Type: core.TypeShow, LogoPath: "/quebec.png", Released: time.Unix(1, 0)}}
	for _, localized := range []bool{true, false} {
		source := Source{
			Catalog: catalog, Visibility: experience.Visibility{Policy: &artworkPolicy{viewer: viewer}},
			Variants: func(*core.Title, string) (*core.ArtworkImages, bool) {
				return &core.ArtworkImages{Logos: []core.ArtworkImageFile{{FilePath: "/quebec.png", ISO639: "fr", ISO3166: "CA"}}}, true
			},
			Discovery: &frontend.DiscoveryFeatures{SelectArtworkFn: func(_ context.Context, _ *core.User, title *core.Title, _ string) frontend.DiscoveryArtworkSelection {
				if !localized {
					return frontend.DiscoveryArtworkSelection{Title: title}
				}
				out := *title
				out.LogoPath = ""
				return frontend.DiscoveryArtworkSelection{Title: &out}
			}},
		}
		ctx := frontend.WithArtworkKinds(context.Background(), map[string]bool{frontend.ImageLogo: true})
		images, _, err := source.List(ctx, frontend.ArtworkRequest{Viewer: viewer, Item: show, Device: core.Device{Language: "fr-FR"}})
		if err != nil {
			t.Fatal(err)
		}
		if (len(images) == 0) != localized {
			t.Errorf("localized %v: %d logos", localized, len(images))
		}
	}
}

func TestEmptyLocalizedLogoKeepsCompatiblePluginVariants(t *testing.T) {
	viewer := &core.User{ID: 1, IsOwner: true}
	for _, title := range []core.Title{
		{Key: core.MovieKey(1), Type: core.TypeMovie, Released: time.Unix(1, 0)},
		{Key: core.ShowKey(2), Type: core.TypeShow, Released: time.Unix(1, 0)},
	} {
		source := Source{
			Catalog: storedArtwork{title.Key: title}, Visibility: experience.Visibility{Policy: &artworkPolicy{viewer: viewer}},
			Variants: func(*core.Title, string) (*core.ArtworkImages, bool) {
				return &core.ArtworkImages{Logos: []core.ArtworkImageFile{
					{FilePath: "/quebec.png", ISO639: "fr", ISO3166: "CA"},
					{FilePath: "/france.png", ISO639: "fr", ISO3166: "FR"},
				}}, true
			},
			Discovery: &frontend.DiscoveryFeatures{SelectArtworkFn: func(_ context.Context, _ *core.User, t *core.Title, _ string) frontend.DiscoveryArtworkSelection {
				out := *t // The cache returns a copy even when localization did nothing.
				return frontend.DiscoveryArtworkSelection{Title: &out}
			}},
		}
		ctx := frontend.WithArtworkKinds(context.Background(), map[string]bool{frontend.ImageLogo: true})
		entries, _, err := source.entries(ctx, frontend.ArtworkRequest{Viewer: viewer, Item: title.Key, Device: core.Device{Language: "fr-FR"}})
		if err != nil || len(entries) != 1 || entries[0].remotePath != "/france.png" {
			t.Errorf("%s: got %+v, %v, want the French plugin logo", title.Type, entries, err)
		}
	}
}

type seriesLogoCatalog struct {
	*catalog.Catalog
	reads, batches int
}

func (c *seriesLogoCatalog) StoredTitle(ctx context.Context, key core.RatingKey) (*core.Title, error) {
	c.reads++
	return c.Catalog.StoredTitle(ctx, key)
}

func (c *seriesLogoCatalog) StoredShowArtworkParents(ctx context.Context, keys []core.RatingKey) (map[core.RatingKey]core.Title, error) {
	c.batches++
	return c.Catalog.StoredShowArtworkParents(ctx, keys)
}

func TestSeriesLogosReusePageParentsIncludingMisses(t *testing.T) {
	viewer := &core.User{ID: 1, IsOwner: true}
	db := store.OpenTest(t)
	cat, err := catalog.New(db, nil, config.Catalog{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cat.Close)
	if err := cat.UpsertDetailedTitles(t.Context(), []core.Title{
		{Key: core.ShowKey(1), Type: core.TypeShow, IDs: core.IDs{TMDB: 1}, Language: "ja", Title: "One"},
		{Key: core.ShowKey(2), Type: core.TypeShow, IDs: core.IDs{TMDB: 2}, LogoPath: "/manual.png", Title: "Two"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "UPDATE catalog_titles SET manual_artwork=? WHERE key=?", core.ManualLogo, core.ShowKey(2)); err != nil {
		t.Fatal(err)
	}
	counted := &seriesLogoCatalog{Catalog: cat}
	source := Source{
		Catalog: counted, Visibility: experience.Visibility{Policy: &artworkPolicy{viewer: viewer}},
		Discovery: &frontend.DiscoveryFeatures{LocalizedLogoFn: func(_ context.Context, show *core.Title, lang string) (string, bool) {
			if show.IDs.TMDB != 1 || show.Type != core.TypeShow || show.Language != "ja" || lang != "fr-FR" {
				t.Fatalf("unexpected series %d, original %q, locale %q", show.Key, show.Language, lang)
			}
			return "/fr.png", true
		}},
	}
	var titles []core.Title
	for id := int64(1); id <= 3; id++ {
		for ep := 1; ep <= 2; ep++ {
			titles = append(titles, core.Title{Key: core.EpisodeKey(id, 1, ep), Type: core.TypeEpisode, ShowKey: core.ShowKey(id), Released: time.Unix(1, 0)})
		}
	}
	ctx := frontend.WithArtworkKinds(context.Background(), map[string]bool{frontend.ImageLogo: true})
	page, err := source.ListPage(ctx, viewer, core.Device{Language: "fr-FR"}, titles)
	if err != nil {
		t.Fatal(err)
	}
	if counted.batches != 1 || counted.reads != 0 {
		t.Errorf("got %d batches, %d individual reads, want 1 batch only", counted.batches, counted.reads)
	}
	for _, title := range titles {
		if got, want := len(page[title.Key]) == 1, title.ShowKey != core.ShowKey(3); got != want {
			t.Errorf("episode %d: has logo %v, want %v", title.Key, got, want)
		}
	}
}
