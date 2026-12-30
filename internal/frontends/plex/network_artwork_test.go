package plex

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"

	artworkservice "github.com/braedonsaunders/ether/internal/artwork/service"
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
)

type networkArtCollections struct {
	*fakeCollections
	logo []byte
}

func (a networkArtCollections) CollectionArtwork(_ context.Context, _ *core.User, _ core.RatingKey, element string, _ int) ([]byte, string, bool, error) {
	return a.logo, "image/png", element == "thumb" || element == "poster", nil
}

func TestNetworkWordmarkTranscode(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  core.RatingKey
		ink  color.Gray
	}{
		{"Networks", core.HomeNetworkKey(213), color.Gray{Y: 0}},
		{"collection", core.SmartKey(12), color.Gray{Y: 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture()
			f.srv.Close()
			const logo = "/wwemzKWzjKYJFfCeiB57q3r4Bcm.png"
			card := core.Collection{Key: tc.key, Title: "Network", Type: core.TypeShow, Kind: "smart", ChildCount: 1,
				LogoIsWordmark: true, LogoPath: logo, PosterPath: logo, GeneratedPoster: tc.key.IsHomeNetwork()}
			f.cols.cols[tc.key] = card
			f.cols.items[tc.key] = []core.Title{breakingBad}
			src := image.NewNRGBA(image.Rect(0, 0, 240, 80))
			draw.Draw(src, image.Rect(10, 10, 230, 70), image.NewUniform(tc.ink), image.Point{}, draw.Src)
			var buf bytes.Buffer
			if err := png.Encode(&buf, src); err != nil {
				t.Fatal(err)
			}
			d := f.srv.currentTestDeps()
			d.Collections = &networkArtCollections{f.cols, buf.Bytes()}
			d.Host.Artwork = artworkservice.Source{
				Collections: d.Collections,
				CollectionCards: func(context.Context, *core.User, []core.RatingKey) (map[core.RatingKey]*core.Collection, error) {
					return map[core.RatingKey]*core.Collection{tc.key: &card}, nil
				},
			}
			f.srv = newTestServer(d)
			defer f.srv.Close()
			thumb := f.srv.collectionDirectory(t.Context(), &card).Thumb
			if tc.key.IsHomeNetwork() {
				pr := &Request{User: &ownerUser, Product: "Plex Web"}
				hub := f.srv.renderCollectionCardHub(withRequest(t.Context(), pr), pr, frontend.Hub{Collections: []core.Collection{card}})
				if len(hub.Directory) != 1 {
					t.Fatalf("missing network card: %+v", hub)
				}
				thumb = hub.Directory[0].Thumb
			}
			rec := f.get(t, "/photo/:/transcode?width=160&height=240&minSize=1&upscale=1&url="+urlEsc(thumb))
			if rec.Code != http.StatusOK {
				t.Fatalf("transcode %s: HTTP %d", thumb, rec.Code)
			}
			img, _, err := image.Decode(rec.Body)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds() != image.Rect(0, 0, 160, 240) {
				t.Fatalf("canvas: %v", img.Bounds())
			}
			bg := color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
			fg := color.GrayModel.Convert(img.At(80, 120)).(color.Gray)
			if bg.A != 255 || fg != tc.ink || (fg.Y == 0 && bg.R < 200) || (fg.Y == 255 && bg.R > 55) {
				t.Fatalf("background %v, logo %v", bg, fg)
			}
		})
	}
}

func TestNetworkArtworkStamps(t *testing.T) {
	card := core.Collection{Key: core.HomeNetworkKey(213), GeneratedPoster: true}
	if got := collectionStamp(&card); got != "2" {
		t.Fatalf("fallback poster stamp = %q", got)
	}
	card.LogoIsWordmark = true
	seen := map[string]bool{}
	for _, path := range []string{"/logo.png", "/logo.webp", "/logo.svg", "/other-logo_2.png"} {
		card.LogoPath = path
		stamp := collectionStamp(&card)
		if !metadataImageRe.MatchString("/library/metadata/"+card.Key.String()+"/thumb/"+stamp) || seen[stamp] || stamp != collectionStamp(&card) {
			t.Fatalf("invalid, duplicate or unstable stamp %q for %s", stamp, path)
		}
		seen[stamp] = true
	}
}

func TestNetworkArtworkPreservesOtherImages(t *testing.T) {
	f := newFixture()
	defer f.srv.Close()
	for _, tc := range []struct {
		name     string
		fill     color.RGBA
		wordmark bool
	}{
		{"opaque fallback", color.RGBA{R: 128, A: 255}, true},
		{"ordinary transparent poster", color.RGBA{A: 100}, false},
	} {
		data := solidPNGBytes(t, tc.fill)
		req := httptest.NewRequest(http.MethodGet, "/photo/:/transcode", nil)
		out, ct, err := f.srv.transformCollectionPhoto(req, data, "image/png", tc.wordmark)
		if err != nil || ct != "image/png" || !bytes.Equal(out, data) {
			t.Fatalf("%s changed: %s %v", tc.name, ct, err)
		}
	}
}

func TestNetworkArtworkRetainedURLPreservesOwnerPoster(t *testing.T) {
	f := newFixture()
	defer f.srv.Close()
	key := core.SmartKey(12)
	card := core.Collection{Key: key, Title: "Network", Type: core.TypeShow, Kind: "smart", ChildCount: 1,
		LogoIsWordmark: true, LogoPath: "/logo.png", PosterPath: "/logo.png"}
	f.cols.cols[key] = card
	f.cols.items[key] = []core.Title{breakingBad}
	source := artworkservice.Source{
		ManualArtworkDB: discoveryDB(t), OwnerDir: t.TempDir(), Collections: f.cols, Visibility: f.srv.visibility(),
		CollectionCards: func(context.Context, *core.User, []core.RatingKey) (map[core.RatingKey]*core.Collection, error) {
			return map[core.RatingKey]*core.Collection{key: &card}, nil
		},
	}
	f.srv.mutateHost(func(host *frontend.Host) { host.Artwork = &source })
	thumb := func() string { return f.srv.collectionDirectory(t.Context(), &card).Thumb + "?collectionCard=1" }
	old := thumb()
	poster := roundOnePNG(t, color.NRGBA{B: 210, A: 128})
	upload := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(poster))
	if err := source.UploadManualArtwork(httptest.NewRecorder(), upload, &ownerUser, key, frontend.ImagePoster); err != nil {
		t.Fatal(err)
	}
	current := thumb()
	if current == old {
		t.Fatal("owner poster did not replace wordmark stamp")
	}
	for _, path := range []string{current, old} {
		rec := f.get(t, "/photo/:/transcode?url="+urlEsc(path))
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), poster) {
			t.Fatalf("owner artwork changed for %s: HTTP %d, got %d bytes, want %d", path, rec.Code, rec.Body.Len(), len(poster))
		}
	}
}
