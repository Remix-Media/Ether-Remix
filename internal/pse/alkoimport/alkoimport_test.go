package alkoimport

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	_ "github.com/braedonsaunders/ether/internal/pse/alko"
	_ "github.com/braedonsaunders/ether/internal/pse/releasedb"
	"github.com/braedonsaunders/ether/internal/store"

	_ "github.com/braedonsaunders/ether/internal/catalog"
)

func TestImport(t *testing.T) {
	ctx := context.Background()
	db, err := store.OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	// 1 : à importer ; 2 : introuvable ; 3 : erreur passagère ; 4 : série.
	for i, f := range []struct {
		kind string
		tmdb int
	}{{"movie", 1}, {"movie", 2}, {"movie", 3}, {"episode", 4}, {"episode", 4}} {
		if _, err := db.ExecContext(ctx, `INSERT INTO pse_alko_files(playback_id,kind,tmdb,filename,filesize,url_sealed) VALUES(?,?,?,'f',1,'x')`, i, f.kind, f.tmdb); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Unix(1_000_000, 0)
	var asked []core.RatingKey
	types := []core.MediaType{}
	published := 0
	s := &Service{DB: db, Pace: time.Nanosecond, Now: func() time.Time { return now },
		Types:    func() []core.MediaType { return types },
		Imported: func() { published++ },
		Fetch: func(ctx context.Context, key core.RatingKey) error {
			asked = append(asked, key)
			switch key.TMDB() {
			case 2:
				return core.ErrNotFound
			case 3:
				return errors.New("réseau")
			}
			typ := "movie"
			if key.Kind() == core.KindShow {
				typ = "show"
			}
			_, err := db.ExecContext(ctx, `INSERT INTO catalog_titles(key,type,tmdb_id,title) VALUES(?,?,?,'t')`, int64(key), typ, key.TMDB())
			return err
		}}
	run := func() Status {
		t.Helper()
		asked = nil
		if err := s.Run(ctx); err != nil {
			t.Fatal(err)
		}
		st, err := s.Status(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	if run(); len(asked) != 0 {
		t.Fatalf("réglage désactivé : %v", asked)
	}
	types = []core.MediaType{core.TypeMovie, core.TypeShow}
	st := run()
	if len(asked) != 4 || st.Imported != 2 || st.NotFound != 1 || st.Failed != 1 || st.Pending != 0 || st.Unmatched != 2 || published != 1 {
		t.Fatalf("premier passage : %v %+v %d", asked, st, published)
	}
	if run(); len(asked) != 0 {
		t.Fatalf("reprise immédiate : %v", asked)
	}
	now = now.Add(errorRetry + time.Second)
	if run(); len(asked) != 1 || asked[0] != core.MovieKey(3) {
		t.Fatalf("nouvel essai après erreur : %v", asked)
	}
	now = now.Add(notFoundRetry + time.Second)
	if run(); len(asked) != 2 {
		t.Fatalf("nouvel essai des introuvables : %v", asked)
	}
	s.Fetch = func(context.Context, core.RatingKey) error { return core.ErrUnsupported }
	now = now.Add(notFoundRetry + errorMax)
	if st := run(); st.Problem != "tmdb" {
		t.Fatalf("TMDB absent : %+v", st)
	}
}
