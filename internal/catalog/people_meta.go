package catalog

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
	"github.com/braedonsaunders/ether/internal/tmdb"
)

func init() {
	store.Register("catalog_person_profiles", 1, `CREATE TABLE catalog_person_profiles (
		person_tmdb BIGINT PRIMARY KEY, known_for TEXT NOT NULL, biography TEXT NOT NULL,
		birthday TEXT NOT NULL, fetched_at BIGINT NOT NULL
	);`)
}

type personMetaEntry struct {
	meta core.PersonMetadata
	at   time.Time
}

func (c *Catalog) savePersonMetadata(ctx context.Context, personID int64, p *tmdb.Person) {
	if personID <= 0 || p == nil {
		return
	}
	meta := core.PersonMetadata{
		KnownFor:   strings.TrimSpace(p.KnownForDepartment),
		Biography:  strings.TrimSpace(p.Biography),
		Birthday:   strings.TrimSpace(p.Birthday),
		Deathday:   strings.TrimSpace(p.Deathday),
		Birthplace: strings.TrimSpace(p.PlaceOfBirth),
	}
	c.personMu.Lock()
	if c.personMeta == nil || len(c.personMeta) >= 2048 {
		c.personMeta = map[int64]personMetaEntry{}
	}
	c.personMeta[personID] = personMetaEntry{meta: meta, at: c.now()}
	c.personMu.Unlock()
	ctx, release := withoutProviderBudget(ctx)
	defer release()
	_, err := c.db.ExecContext(ctx, `INSERT INTO catalog_person_profiles(person_tmdb,known_for,biography,birthday,fetched_at)
		VALUES(?,?,?,?,?) ON CONFLICT(person_tmdb) DO UPDATE SET known_for=excluded.known_for,
		biography=excluded.biography,birthday=excluded.birthday,fetched_at=excluded.fetched_at`,
		personID, meta.KnownFor, meta.Biography, meta.Birthday, c.now().Unix())
	if err != nil && ctx.Err() == nil {
		c.log.Debug("catalog: save person profile", "err", err)
	}
}

func (c *Catalog) invalidateChangedPeople(ctx context.Context, ids []int64) (refreshResult, error) {
	result := make(refreshResult, len(ids))
	for chunk := range store.Chunks(ids, 500) {
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		if _, err := c.db.ExecContext(ctx, `UPDATE catalog_person_profiles SET fetched_at=0 WHERE person_tmdb IN (`+placeholders(len(args))+`) AND fetched_at<>0`, args...); err != nil {
			return result, err
		}
		c.personMu.Lock()
		for _, id := range chunk {
			delete(c.personMeta, id)
			delete(c.personWhole, id)
			delete(c.personHydrated, id)
			result[id] = refreshProcessed
		}
		c.personMu.Unlock()
	}
	return result, nil
}

// personMetadataWait is how long the first read of a person waits for the
// provider. A client that reads once would otherwise show no biography.
const personMetadataWait = 1500 * time.Millisecond

// PersonMetadata returns cached provider profile metadata for a person.
// Unless prefetch is true, it refreshes a stale entry in the background, and
// waits up to personMetadataWait for one it has never read.
func (c *Catalog) PersonMetadata(ctx context.Context, personID int64, prefetch bool) core.PersonMetadata {
	if personID <= 0 {
		return core.PersonMetadata{}
	}
	now := c.now()
	c.personMu.Lock()
	entry, ok := c.personMeta[personID]
	c.personMu.Unlock()
	if ok && now.Sub(entry.at) < 24*time.Hour {
		return entry.meta
	}
	meta, known := entry.meta, ok
	if !ok {
		// The table outlives a restart; it holds neither the death nor the birthplace.
		err := c.db.QueryRowContext(ctx, `SELECT known_for,biography,birthday FROM catalog_person_profiles WHERE person_tmdb=?`,
			personID).Scan(&meta.KnownFor, &meta.Biography, &meta.Birthday)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return meta
		}
		known = err == nil
	}
	if prefetch {
		return meta
	}
	wait := time.Duration(0)
	if !known {
		wait = personMetadataWait
	}
	c.ensurePersonMetadata(ctx, personID, wait)
	c.personMu.Lock()
	defer c.personMu.Unlock()
	if entry, ok := c.personMeta[personID]; ok {
		return entry.meta
	}
	return meta
}

func (c *Catalog) ensurePersonMetadata(ctx context.Context, personID int64, wait time.Duration) {
	client := c.tmdb()
	if personID <= 0 || !c.TMDBConfigured() {
		return
	}
	pd, ok := client.(personDetailsSource)
	if !ok {
		return
	}
	_ = c.hydrate(ctx, "person-meta:"+strconv.FormatInt(personID, 10), wait, func(hctx context.Context) error {
		bctx, cancel := context.WithTimeout(hctx, 3*time.Second)
		defer cancel()
		p, err := pd.PersonDetails(bctx, personID)
		if err == nil && p != nil {
			c.savePersonMetadata(hctx, personID, p)
			if pc, ok := client.(personCreditsTMDB); ok {
				c.completePersonCredits(hctx, client, pc, personID)
			}
		}
		return nil
	})
}

// completePersonCredits stores the whole filmography in the background:
// whoever reads the profile shows it too, and a few titles seen on detail
// pages are not it. It outlives the profile read that starts it.
func (c *Catalog) completePersonCredits(ctx context.Context, client TMDB, pc personCreditsTMDB, personID int64) {
	if c.filmographyStored(personID) || !c.beginBackground() {
		return
	}
	// The wait below is not the reader's.
	ctx = context.WithValue(context.WithoutCancel(ctx), waitBudgetKey{}, struct{}{})
	go func() {
		defer c.background.Done()
		c.fetchFilmography(ctx, client, pc, personID, hydrateBudget)
	}()
}

// personFilmographyWait is how long a person's page waits for a filmography
// never read before. Past it the page shows the titles already stored, and
// the next read has the rest.
const personFilmographyWait = 2500 * time.Millisecond

// ensureFilmography stores a person's whole filmography unless that was done
// in the last day, and waits for it at most wait. The rows of one page ask
// together and share one fetch.
func (c *Catalog) ensureFilmography(ctx context.Context, personID int64, wait time.Duration) {
	client := c.tmdb()
	if personID <= 0 || !c.TMDBConfigured() || c.filmographyStored(personID) {
		return
	}
	if pc, ok := client.(personCreditsTMDB); ok {
		c.fetchFilmography(ctx, client, pc, personID, wait)
	}
}

func (c *Catalog) fetchFilmography(ctx context.Context, client TMDB, pc personCreditsTMDB, personID int64, wait time.Duration) {
	_ = c.hydrate(ctx, "person-credits:"+strconv.FormatInt(personID, 10), wait, func(hctx context.Context) error {
		// Another reader may have stored it while this one waited for a slot.
		if !c.filmographyStored(personID) {
			c.hydratePersonCredits(hctx, client, pc, personID, 0)
		}
		return nil
	})
}

func (c *Catalog) filmographyStored(personID int64) bool {
	c.personMu.Lock()
	defer c.personMu.Unlock()
	at, ok := c.personWhole[personID]
	return ok && c.now().Sub(at) < 24*time.Hour
}
