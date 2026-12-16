package plex

import (
	"context"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

type decisionMarkPlayback struct {
	*fakePlayback
	explicit []bool
}

func (p *decisionMarkPlayback) PrepareWithin(ctx context.Context, _ time.Duration, _ *core.User, _ core.RatingKey, _ core.ClientCaps, _ string, _ bool) (*core.PlaySession, error) {
	p.explicit = append(p.explicit, core.ExplicitPlay(ctx))
	return nil, core.ErrNotAvailable
}

// AllDebrid ne débloque que pour une lecture explicite, y compris quand la
// demande rejoint une préparation lancée par l'ouverture de la fiche.
func TestPlayAdmissionWaitsForSourceAsExplicitPlay(t *testing.T) {
	cases := []struct {
		name, path, product string
		want                bool
	}{
		{"decision", "decision", "Plex for Mac", true},
		{"start sans décision", "start.m3u8", "Plex for Mac", true},
		{"outil de bibliothèque", "decision", libraryToolProducts[0], false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture()
			defer f.srv.Close()
			p := &decisionMarkPlayback{fakePlayback: f.playback}
			f.srv.setPlayback(p)
			f.request(t, "GET", "/video/:/transcode/universal/"+tc.path+
				"?path=/library/metadata/1000000000000550&session=s&hasMDE=1&directPlay=1&mediaIndex=0&partIndex=0",
				map[string]string{"X-Plex-Product": tc.product, "X-Plex-Client-Identifier": "c", "X-Plex-Session-Identifier": "s"})
			if len(p.explicit) == 0 {
				t.Fatal("la source n'a pas été préparée")
			}
			if p.explicit[0] != tc.want {
				t.Fatalf("lecture explicite = %v, attendu %v", p.explicit[0], tc.want)
			}
		})
	}
}
