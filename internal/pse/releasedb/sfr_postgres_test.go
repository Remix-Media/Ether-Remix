package releasedb

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestSFRPostgresSearchKeepsNullEpisodePacks(t *testing.T) {
	dsn := os.Getenv("PSE_SFR_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("PSE_SFR_TEST_POSTGRES absent")
	}
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	reader := &pgxSFR{conn: conn}
	defer reader.close()
	_, err = conn.Exec(ctx, `
CREATE TEMP TABLE sfr_test_items (
  id text PRIMARY KEY, raw_title text, size bigint, info_hash text,
  tmdb_id bigint, tmdb_media_type text, updated_at bigint, created_at bigint,
  parsed_data jsonb, languages text[], privacy text
);
INSERT INTO sfr_test_items
SELECT id, 'Serie.S01.FRENCH.1080p', 0, repeat(id, 40), 42, 'tv', 1, 1, parsed, '{fr}', 'public'
FROM (VALUES ('a', '{"seasons":[1],"episodes":[1]}'::jsonb),
             ('b', '{"seasons":[2],"episodes":null}'::jsonb),
             ('c', '{"seasons":[1],"episodes":null}'::jsonb),
             ('d', '{"seasons":[1],"episodes":[]}'::jsonb),
             ('e', '{"seasons":[1]}'::jsonb),
             ('f', '{"seasons":[1],"episodes":[2]}'::jsonb)) AS examples(id, parsed);
`)
	if err != nil {
		t.Fatal(err)
	}
	query := strings.Replace(sfrSearchSQL, "public.torrent_items", "pg_temp.sfr_test_items", 1)
	rows, err := reader.read(ctx, 4, query, "", int64(42), false, 4, "tv", 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	if !slices.Equal(ids, []string{"c", "d", "e", "f"}) {
		t.Fatalf("lignes PostgreSQL retenues : %v", ids)
	}
}
