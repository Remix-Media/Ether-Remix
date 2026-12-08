package stremio

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLibnupAccountStreamsUsesDeclaredItemRoute(t *testing.T) {
	const item = "12345678-1234-1234-1234-123456789abc"
	for _, exposed := range []bool{false, true} {
		t.Run(map[bool]string{false: "unsupported", true: "supported"}[exposed], func(t *testing.T) {
			streamCalls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/personal/manifest.json":
					if exposed {
						_, _ = w.Write([]byte(`{"id":"libnup","name":"Libnup","version":"1.0.0","resources":[{"name":"stream","types":["movie"],"idPrefixes":["tt","libnup:"]}],"types":["movie"],"catalogs":[]}`))
					} else {
						_, _ = w.Write([]byte(`{"id":"libnup","name":"Libnup","version":"1.0.0","resources":["meta"],"types":["movie"],"catalogs":[]}`))
					}
				case "/personal/stream/movie/libnup:" + item + ".json":
					streamCalls++
					_, _ = w.Write([]byte(`{"streams":[{"name":"Libnup (original)","title":"Movie.mkv","url":"https://media.example/original"}]}`))
				default:
					t.Errorf("unexpected route: %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			streams, err := LibnupAccountStreams(context.Background(), server.Client(), server.URL+"/personal/manifest.json", item)
			if exposed && (err != nil || len(streams) != 1 || streamCalls != 1) {
				t.Fatalf("streams=%v err=%v calls=%d", streams, err, streamCalls)
			}
			if !exposed && (err == nil || streamCalls != 0) {
				t.Fatal("unsupported stream resource was used")
			}
			if _, err = LibnupAccountStreams(context.Background(), server.Client(), server.URL+"/personal/manifest.json", "../../secret"); err == nil {
				t.Fatal("unsafe item accepted")
			}
		})
	}
}
