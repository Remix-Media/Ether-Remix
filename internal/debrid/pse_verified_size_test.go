package debrid

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/braedonsaunders/ether/internal/core"
)

// sizedLink fait annoncer à Link la taille réelle du fichier, comme le
// champ filesize d'AllDebrid, au lieu de celle du catalogue.
type sizedLink struct {
	Provider
	size int64
}

func (p sizedLink) Link(ctx context.Context, h Handle) (DirectLink, error) {
	dl, err := p.Provider.Link(ctx, h)
	if err == nil {
		dl.Size = p.size
	}
	return dl, err
}

// openVerified déverrouille un Alkodique dont le catalogue annonce size
// alors qu'AllDebrid sert le fichier réel du banc.
func openVerified(t *testing.T, size func(real int64) int64) (*harness, Payload, core.MediaSource, error) {
	t.Helper()
	h := newHarness(t, 256<<10, "alldebrid")
	real := int64(len(h.media.data))
	h.svc.mu.Lock()
	for _, e := range h.svc.entries {
		e.p = sizedLink{e.p, real}
	}
	h.svc.mu.Unlock()
	r := core.Release{ID: "sfr-alko:size", Name: "Movie.2024.1080p.mkv", Size: size(real), Protocol: core.ProtocolHTTP, StreamDebrid: "alldebrid", StreamURL: "https://alldebrid.com/f/verified"}
	ctx := core.WithExplicitPlay(context.Background())
	data, err := NewIndexer(nil, h.svc).FetchNZB(ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	p, err := DecodePayload(data)
	if err != nil {
		t.Fatal(err)
	}
	engine := NewEngine(h.svc, EngineOptions{Cache: newMemCache(), Inner: &fakeInner{}, BlockSize: testBlock, HedgeDelay: -1, Logger: h.svc.log})
	t.Cleanup(func() { engine.Close() })
	src, err := engine.Open(ctx, r.ID, data)
	return h, p, src, err
}

func TestVerifiedFileTakesProviderSizeWithinRounding(t *testing.T) {
	h, p, src, err := openVerified(t, func(real int64) int64 { return real + 3<<20 }) // arrondi Gio du catalogue
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	if real := int64(len(h.media.data)); p.Size != real || src.Size() != real {
		t.Fatalf("size %d / %d, want %d", p.Size, src.Size(), real)
	}
	if got := readAll(t, src); !bytes.Equal(got, h.media.data) {
		t.Fatal("wrong streamed bytes")
	}
	prov := h.provs["alldebrid-0"]
	if prov.callCount("link") != 1 {
		t.Fatalf("link calls = %d", prov.callCount("link"))
	}
	for _, op := range []string{"find", "check", "acquire", "remove"} {
		if prov.callCount(op) != 0 {
			t.Fatalf("unexpected %s", op)
		}
	}
}

func TestVerifiedFileKeepsCatalogueSizeBeyondRounding(t *testing.T) {
	far := func(real int64) int64 { return real + 64<<20 }
	h, p, src, err := openVerified(t, far)
	if want := far(int64(len(h.media.data))); p.Size != want {
		t.Fatalf("size %d, want catalogue %d", p.Size, want)
	}
	if err == nil {
		defer src.Close()
		buf := make([]byte, 1024)
		_, err = src.(interface {
			ReadAtContext(context.Context, []byte, int64) (int, error)
		}).ReadAtContext(context.Background(), buf, 0)
	}
	if !errors.Is(err, core.ErrArticleCorrupt) {
		t.Fatalf("err = %v, want ErrArticleCorrupt", err)
	}
}
