package app

import (
	"errors"
	"testing"
	"time"
)

// Une action de la console fait relire aussitôt ; une reconstruction attend.
func TestPSENoIndexFresh(t *testing.T) {
	at := time.Now()
	c := pseNoIndex{loaded: true, gen: 1, builds: 1, at: at}
	for _, tc := range []struct {
		name        string
		c           pseNoIndex
		gen, builds uint64
		after       time.Duration
		want        bool
	}{
		{"jamais lu", pseNoIndex{}, 0, 0, 0, false},
		{"inchangé", c, 1, 1, time.Hour, true},
		{"action de la console", c, 2, 1, 0, false},
		{"reconstruction récente", c, 1, 2, time.Second, true},
		{"reconstruction ancienne", c, 1, 2, pseNoIndexRebuildEvery, false},
		{"erreur récente", pseNoIndex{loaded: true, err: errors.New("x"), at: at}, 0, 0, time.Second, true},
		{"erreur ancienne", pseNoIndex{loaded: true, err: errors.New("x"), at: at}, 0, 0, pseNoIndexRetry, false},
	} {
		if got := tc.c.fresh(tc.gen, tc.builds, at.Add(tc.after)); got != tc.want {
			t.Errorf("%s : %v", tc.name, got)
		}
	}
}
