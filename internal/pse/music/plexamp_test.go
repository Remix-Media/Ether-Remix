package music

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	dz "github.com/Cycl0o0/OpenDeezer/v3/sdk/deezer"
	"github.com/braedonsaunders/ether/internal/frontend"
	"github.com/braedonsaunders/ether/internal/frontends/plex/model"
	"github.com/braedonsaunders/ether/internal/store"
)

func TestPlexampQueueItemIDs(t *testing.T) {
	s := NewServer(Options{Library: NewLibrary(store.OpenTest(t))})
	pq := &psemQueue{owner: 7, tracks: []Track{{ID: 1}, {ID: 2}, {ID: 3}}}
	psemStore(pq)
	var mc *model.MediaContainer
	p := frontend.PSEMusicPlex{Write: func(_ http.ResponseWriter, _ *http.Request, v any) { mc = v.(*model.MediaContainer) }}
	call := func(method, suffix string) {
		t.Helper()
		mc = nil
		if !s.ServePlex(httptest.NewRecorder(), httptest.NewRequest(method, fmt.Sprintf("/playQueues/%d%s", pq.id, suffix), nil), 7, p) || mc == nil {
			t.Fatal("missing queue")
		}
	}
	call("GET", "")
	id := mc.Metadata[1].PlayQueueItemID
	if id <= 0 || id > math.MaxInt32 || id == mc.Metadata[0].PlayQueueItemID {
		t.Fatalf("invalid item %d", id)
	}
	call("GET", fmt.Sprintf("?playQueueItemID=%d", id))
	data, err := model.Marshal(mc, model.JSON)
	if err != nil || !bytes.Contains(data, []byte(fmt.Sprintf(`"playQueueSelectedItemID":%d`, id))) || pq.selected != 1 {
		t.Errorf("selection %d: %v", pq.selected, err)
	}
	call("DELETE", fmt.Sprintf("/items/%d", id))
	if len(mc.Metadata) != 2 || mc.Metadata[1].RatingKey != psemKey(psemTrack, 3) {
		t.Error("wrong item deleted")
	}
}

func TestPlexampFinalBlock(t *testing.T) {
	for _, skip := range []int64{0, 41} {
		dec, err := dz.NewStripeDecryptor("12345")
		if err != nil {
			t.Fatal(err)
		}
		raw := bytes.Repeat([]byte{93}, 2048*3+417)
		r := &odReader{ctx: t.Context(), body: io.NopCloser(bytes.NewReader(raw)), dec: dec, size: int64(len(raw)), skip: skip, pos: skip, bodyPos: skip}
		got, err := io.ReadAll(r)
		if err != nil || int64(len(got)) != r.size-skip || !bytes.HasSuffix(got, raw[len(raw)-417:]) {
			t.Errorf("skip %d length %d err %v", skip, len(got), err)
		}
	}
}

func TestPlexampFormats(t *testing.T) {
	for _, tc := range []struct {
		cfg  Settings
		want bool
	}{
		{Settings{}, false}, {Settings{OpenDeezer: true}, false}, {Settings{OpenDeezer: true, OpenDeezerARL: "fixture"}, true}, {Settings{Audius: "first"}, true},
		{Settings{OpenDeezer: true, OpenDeezerARL: "fixture", Audius: "last"}, true}, {Settings{Audius: "last", Debrid: true}, false},
		{Settings{Audius: "first", EclipseURLs: "fixture"}, false}, {Settings{Audius: "last", HiFiURL: "fixture"}, false},
	} {
		s := NewServer(Options{LossyOnly: tc.cfg.LossyOnly()})
		mime, ext := s.contentType()
		if (mime == "audio/mpeg" && ext == "mp3") != tc.want {
			t.Errorf("want MP3=%v got %s %s", tc.want, mime, ext)
		}
		if _, ext = s.trackContentType(Track{Container: "flac", MIME: "audio/flac"}); ext != "flac" {
			t.Error("explicit format overridden")
		}
	}
}

func TestPlexampQueueRanges(t *testing.T) {
	for id := int64(7_000_000_001); id <= 7_000_000_480; id++ {
		base := psemItemBase(id)
		if base < 0 || base+psemQueueCapacity > math.MaxInt32 {
			t.Fatal(id)
		}
		for prev := max(int64(7_000_000_001), id-199); prev < id; prev++ {
			other := psemItemBase(prev)
			if base < other+psemQueueCapacity && other < base+psemQueueCapacity {
				t.Fatal(id, prev)
			}
		}
	}
}
