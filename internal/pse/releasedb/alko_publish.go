package releasedb

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
	"github.com/braedonsaunders/ether/internal/releaseparse"
)

// Publication des fichiers de la source « Alkodiques (API StreamFusion) »
// (internal/pse/alko) dans pse_releases : seulement les titres du catalogue,
// tous les épisodes. Le miroir complet reste dans pse_alko_files.

const (
	// AlkoSourceID identifie les releases de la source Alkodiques.
	AlkoSourceID = "remix-alko"
	// AlkoIndexerName est le nom affiché de la source.
	AlkoIndexerName = "Alkodiques (API StreamFusion)"
)

// AlkoDefaultURL est l'adresse interne conseillée par SFR (page /admin/api-keys#alko).
const AlkoDefaultURL = "http://stream-fusion:8080"

// AlkoValidateURL vérifie l'adresse de l'API : http ou https, un hôte, aucun
// identifiant, paramètre ni fragment. L'hôte peut être privé (réseau Docker).
func AlkoValidateURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(raw, " \r\n\t") {
		return "", errors.New("adresse http(s)://hôte[:port] attendue, sans identifiants, paramètres ni fragment")
	}
	return strings.TrimRight(raw, "/"), nil
}

// AlkoAPIEnabled est l'unique définition de « source active » : activée
// (PSE_ALKO), adresse valide (celle par défaut si vide) et clé renseignée.
func AlkoAPIEnabled() bool {
	if !isOn("PSE_ALKO") || strings.TrimSpace(pseenv.Get("PSE_ALKO_KEY")) == "" {
		return false
	}
	raw := strings.TrimSpace(pseenv.Get("PSE_ALKO_URL"))
	if raw == "" {
		raw = AlkoDefaultURL
	}
	_, err := AlkoValidateURL(raw)
	return err == nil
}

// alkoMirrorReady : le miroir local a connu au moins une lecture complète
// réussie. Tant que ce n'est pas le cas (SFR trop ancien, clé fausse, première
// synchronisation en cours), le chemin PostgreSQL des Alkodiques continue.
var alkoMirrorReady atomic.Bool

// SetAlkoMirrorReady est appelé par internal/pse/alko.
func SetAlkoMirrorReady(ready bool) { alkoMirrorReady.Store(ready) }

// AlkoPostgresIgnored : le chemin PostgreSQL des Alkodiques est coupé, la
// source API est active et son miroir rempli.
func AlkoPostgresIgnored() bool { return AlkoAPIEnabled() && alkoMirrorReady.Load() }

// AlkoFile est un fichier vérifié du miroir. URL est privé : jamais journalisé.
type AlkoFile struct {
	ID, Kind, Name, URL string
	Size, TMDB          int64
	Season, Episode     int
	// VerifiedBy : méthode d'identification du producteur, vide si l'API ne la transmet pas.
	VerifiedBy string
}

// États de publication d'un fichier.
const (
	AlkoPublished = 1
	AlkoSkipped   = 2
)

// AlkoState est l'issue de la publication d'un fichier.
type AlkoState struct {
	LabelState int
	State      int
	ReleaseID  string
	TitleKey   core.RatingKey
	Reason     string
}

// AlkoResult : l'état des fichiers jugés (absents : titre pas encore au
// catalogue) et les titres à recalculer.
type AlkoResult struct {
	States  map[string]AlkoState
	Touched []core.RatingKey
}

// AlkoGone décrit une publication à retirer.
type AlkoGone struct {
	PlaybackID, ReleaseID string
	TitleKey              core.RatingKey
}

// AlkoLanguage : audio français, MULTi ou VOSTFR, ou sous-titres français.
func AlkoLanguage(name string) bool { return sfrAlkoLanguage(name) }

// AlkoRelease construit la release d'un fichier vérifié : ID et GUID
// « sfr-alko:<playback_id> » (core.IsVerifiedFile), lien source, aucune empreinte
// de torrent ni lien magnet. false : lien invalide ou taille inconnue.
// langFR reste accepté pour compatibilité ; la VF est garantie par la source.
func AlkoRelease(f AlkoFile, langFR bool) (core.Release, bool) {
	if f.ID == "" || f.Size <= 0 || !core.ValidAllDebridFileURL(f.URL) {
		return core.Release{}, false
	}
	info := releaseparse.Parse(f.Name)
	// Alkodiques guarantees a French audio track, even without a filename tag.
	if !slices.Contains(info.Languages, "french") {
		info.Languages = append(info.Languages, "french")
	}
	id := core.VerifiedFileIDPrefix + f.ID
	rel := core.Release{ID: id, GUID: id, Name: f.Name, Size: f.Size, Protocol: core.ProtocolHTTP, Indexer: AlkoIndexerName, IndexerID: AlkoSourceID,
		TitleIDs: core.IDs{TMDB: f.TMDB}, Info: info, StreamURL: f.URL, StreamDebrid: "alldebrid", StreamOnDemand: true,
		DebridCached: []string{"alldebrid"}}
	if f.Kind == "episode" && releaseparse.TrustedAlkoNumbering(f.VerifiedBy) {
		rel.AlkoSeason, rel.AlkoEpisode = f.Season, f.Episode
	}
	return rel, true
}

// AlkoPublisher écrit les fichiers vérifiés dans pse_releases et la
// bibliothèque de références.
type AlkoPublisher struct {
	Changed  func()
	DB       *sql.DB
	Remember func(context.Context, core.RatingKey, []core.Release)
	// Select returns the owner's rejection reason before publication.
	Select func(context.Context, core.RatingKey, core.Release) (string, error)
	// Retain persists the already selected references and propagates errors.
	Retain func(context.Context, core.RatingKey, []core.Release) error
	Now    func() time.Time
}

func (p *AlkoPublisher) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

// Publish publie ceux des fichiers dont le titre est au catalogue. Un fichier
// écarté (sélection, association, numéro hors limites) est rendu à l'état
// AlkoSkipped. Le recalcul des titres touchés est laissé à l'appelant (Refresh).
func (p *AlkoPublisher) Publish(ctx context.Context, files []AlkoFile, langFR bool) (AlkoResult, error) {
	res := AlkoResult{States: map[string]AlkoState{}}
	st := NewStore(p.DB)
	ids := map[core.MediaType][]int64{}
	seen := map[core.MediaType]map[int64]bool{core.TypeMovie: {}, core.TypeShow: {}}
	for _, f := range files {
		typ := alkoType(f.Kind)
		if typ == "" || seen[typ][f.TMDB] {
			continue
		}
		seen[typ][f.TMDB] = true
		ids[typ] = append(ids[typ], f.TMDB)
	}
	keys := map[core.MediaType]map[int64]core.RatingKey{}
	var lookup []core.RatingKey
	for typ, list := range ids {
		m := map[int64]core.RatingKey{}
		for i := 0; i < len(list); i += 500 {
			part, err := st.sfrKeys(ctx, typ, list[i:min(i+500, len(list))])
			if err != nil {
				return res, err
			}
			for tmdb, key := range part {
				m[tmdb] = key
				lookup = append(lookup, key)
			}
		}
		keys[typ] = m
	}
	if len(lookup) == 0 {
		return res, nil
	}
	requests, err := AssociationRequestsFor(ctx, p.DB, lookup)
	if err != nil {
		return res, err
	}
	retainCtx := ctx
	if p.Select != nil && p.Retain != nil {
		// Retain skips Library.Accept because Select runs here, before
		// grouping. Invalidate this entire batch if pruning intervenes.
		epoch, err := selectionEpoch(ctx, p.DB)
		if err != nil {
			return res, err
		}
		retainCtx = context.WithValue(ctx, preselectedEpoch{}, epoch)
	}
	var evidence AlkoEvidence
	var batch []Release
	references := map[core.RatingKey][]core.Release{}
	touched := map[core.RatingKey]bool{}
	for _, f := range files {
		typ := alkoType(f.Kind)
		key, ok := keys[typ][f.TMDB]
		if typ == "" || !ok {
			continue // le titre n'est pas (encore) au catalogue
		}
		season, episode := 0, 0
		if typ == core.TypeShow {
			season, episode = f.Season, f.Episode
		}
		skip := AlkoState{State: AlkoSkipped, Reason: "invalid_file"}
		rel, ok := AlkoRelease(f, langFR)
		// EpisodeKey tient la saison sur 3 chiffres et l'épisode sur 4.
		if !ok {
			res.States[f.ID] = skip
			continue
		}
		if season < 0 || season > 999 || episode < 0 || episode > 9999 || (typ == core.TypeShow && episode == 0) {
			skip.Reason = "episode_out_of_bounds"
			res.States[f.ID] = skip
			continue
		}
		request, known := AssociationRequest(requests, key, season, episode)
		skip.Reason = "missing_catalogue_identity"
		if known {
			if err := evidence.Bind(ctx, p.DB, request, &rel); err != nil {
				return res, err
			}
			skip.LabelState = evidence.labelState
			skip.Reason = releaseparse.AssociationReason(request, rel)
			if skip.Reason == "" {
				skip.Reason = releaseparse.ReferenceReason(rel)
			}
		}
		if skip.Reason != "" {
			res.States[f.ID] = skip
			continue
		}
		referenceKey := key
		if typ == core.TypeShow {
			referenceKey = core.EpisodeKey(key.TMDB(), season, episode)
		}
		if p.Select != nil {
			reason, err := p.Select(ctx, referenceKey, rel)
			if err != nil {
				return res, err
			}
			if reason != "" {
				skip.Reason = reason
				res.States[f.ID] = skip
				continue
			}
		}
		saved := FromCore(core.Title{Key: key, Type: typ}, season, episode, AlkoSourceID, rel, []string{"alldebrid"})
		batch = append(batch, saved)
		res.States[f.ID] = AlkoState{LabelState: skip.LabelState, State: AlkoPublished, ReleaseID: saved.ID, TitleKey: key}
		references[referenceKey] = append(references[referenceKey], rel)
		touched[key] = true
	}
	for key, rs := range references {
		if p.Retain != nil {
			if err := p.Retain(retainCtx, key, rs); err != nil {
				return res, err
			}
		}
	}
	if err := publishBatch(ctx, st, p.Remember, p.now(), batch, references, nil); err != nil {
		return res, err
	}
	for k := range touched {
		res.Touched = append(res.Touched, k)
	}
	return res, nil
}

func alkoType(kind string) core.MediaType {
	switch kind {
	case "movie":
		return core.TypeMovie
	case "episode":
		return core.TypeShow
	}
	return ""
}

// Refresh recalcule les titres touchés (catalogue « lisible uniquement »).
func (p *AlkoPublisher) Refresh(ctx context.Context, keys []core.RatingKey) error {
	return refreshPlayable(ctx, NewStore(p.DB), keys)
}

// Forget retire des publications (fichier supprimé, changé de titre ou écarté)
// des releases et de la bibliothèque de références.
func (p *AlkoPublisher) Forget(ctx context.Context, gone []AlkoGone) error {
	if len(gone) == 0 {
		return nil
	}
	keys := map[core.RatingKey]bool{}
	for i := 0; i < len(gone); i += alkoChunk {
		part := gone[i:min(i+alkoChunk, len(gone))]
		var rels, refs []any
		for _, g := range part {
			if g.ReleaseID != "" {
				rels = append(rels, g.ReleaseID)
				if g.TitleKey != 0 {
					keys[g.TitleKey] = true
				}
			}
			refs = append(refs, core.VerifiedFileIDPrefix+g.PlaybackID)
		}
		if len(rels) > 0 {
			args := append([]any{AlkoSourceID}, rels...)
			if _, err := p.DB.ExecContext(ctx, `DELETE FROM pse_releases WHERE source_id=? AND id IN (`+qmarks(len(rels))+`)`, args...); err != nil {
				return err
			}
		}
		args := append([]any{AlkoSourceID}, refs...)
		if _, err := p.DB.ExecContext(ctx, `DELETE FROM pse_release_library WHERE source_id=? AND release_id IN (`+qmarks(len(refs))+`)`, args...); err != nil {
			return err
		}
	}
	list := make([]core.RatingKey, 0, len(keys))
	for k := range keys {
		list = append(list, k)
	}
	return refreshPlayable(ctx, NewStore(p.DB), list)
}

// ForgetAll retire toutes les publications de la source (autre serveur).
func (p *AlkoPublisher) ForgetAll(ctx context.Context) error {
	rows, err := p.DB.QueryContext(ctx, `SELECT DISTINCT title_key FROM pse_releases WHERE source_id=?`, AlkoSourceID)
	if err != nil {
		return err
	}
	var keys []core.RatingKey
	for rows.Next() {
		var k int64
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, core.RatingKey(k))
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if _, err := p.DB.ExecContext(ctx, `DELETE FROM pse_releases WHERE source_id=?`, AlkoSourceID); err != nil {
		return err
	}
	if _, err := p.DB.ExecContext(ctx, `DELETE FROM pse_release_library WHERE source_id=?`, AlkoSourceID); err != nil {
		return err
	}
	if err := p.Finalize(ctx); err != nil {
		return err
	}
	return refreshPlayable(ctx, NewStore(p.DB), keys)
}

// alkoChunk borne le nombre de lignes d'une même instruction d'écriture : un
// écrivain SQLite tient la base pour tous les autres tant qu'elle dure.
const alkoChunk = 100

// Touch garde les observations de la source à jour entre deux synchronisations.
func (p *AlkoPublisher) Touch(ctx context.Context) error {
	_, err := p.writeKeyBatches(ctx, 5*alkoChunk,
		`SELECT title_key,id FROM pse_releases WHERE source_id=?`, []any{AlkoSourceID},
		`UPDATE pse_releases SET last_seen=? WHERE source_id=? AND (title_key,id)`, []any{p.now().Unix(), AlkoSourceID})
	return err
}

// Les deux tables ont un index (source_id,title_key). Lire les clés avant
// d'ouvrir l'écrivain SQLite, puis ne modifier que les couples effectivement
// lus, y compris si un même titre couvre plusieurs tranches.
func (p *AlkoPublisher) writeKeyBatches(ctx context.Context, limit int, read string, filters []any, write string, params []any) (int, error) {
	var cursor []any
	var changed int
	for {
		query := `SELECT title_key,id FROM (` + read + `) AS candidates`
		if cursor != nil {
			query += ` WHERE (title_key,id)>(?,?)`
		}
		args := append(slices.Clone(filters), cursor...)
		rows, err := p.DB.QueryContext(ctx, query+` ORDER BY title_key,id LIMIT ?`, append(args, limit)...)
		if err != nil {
			return changed, err
		}
		keys := make([]any, 0, 2*limit)
		for rows.Next() {
			var title int64
			var id string
			if err := rows.Scan(&title, &id); err != nil {
				rows.Close()
				return changed, err
			}
			keys = append(keys, title, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return changed, err
		}
		if len(keys) == 0 {
			return changed, nil
		}
		// PostgreSQL infère du texte pour une colonne VALUES sans type.
		values := strings.TrimSuffix(strings.Repeat("(CAST(? AS BIGINT),?),", len(keys)/2), ",")
		result, err := p.DB.ExecContext(ctx, write+` IN (VALUES `+values+`)`, append(params, keys...)...)
		if err != nil {
			return changed, err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return changed, err
		}
		changed += int(n)
		cursor = keys[len(keys)-2:]
	}
}

func qmarks(n int) string { return "?" + strings.Repeat(",?", n-1) }

// Identifiants des anciennes lignes des Alkodiques lues par PostgreSQL : le nom
// de source des releases (sfr-db) et la source de leurs références chiffrées
// (ligne d'indexeur remix-sfr-search, ID « sfr-alko:… »).
const (
	alkoPostgresName    = "StreamFusion Reborn (Alkodiques)"
	alkoPostgresLibrary = "remix-sfr-search"
)

// DropPostgresDuplicates supprime les anciennes lignes sfr-db des Alkodiques et
// leurs références, devenues des doublons du miroir. Les torrents SFR ne sont
// pas touchés. Renvoie le nombre de releases retirées.
func (p *AlkoPublisher) DropPostgresDuplicates(ctx context.Context) (int, error) {
	rows, err := p.DB.QueryContext(ctx, `SELECT DISTINCT title_key FROM pse_releases WHERE source_id=? AND source_name=?`, SFRSourceID, alkoPostgresName)
	if err != nil {
		return 0, err
	}
	var keys []core.RatingKey
	for rows.Next() {
		var k int64
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return 0, err
		}
		keys = append(keys, core.RatingKey(k))
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	releases := []any{SFRSourceID, alkoPostgresName}
	n, err := p.writeKeyBatches(ctx, alkoChunk,
		`SELECT title_key,id FROM pse_releases WHERE source_id=? AND source_name=?`, releases,
		`DELETE FROM pse_releases WHERE source_id=? AND source_name=? AND (title_key,id)`, releases)
	if err != nil {
		return n, err
	}
	scope := []any{alkoPostgresLibrary, core.VerifiedFileIDPrefix + "%"}
	_, err = p.writeKeyBatches(ctx, alkoChunk,
		`SELECT title_key,release_id AS id FROM pse_release_library WHERE source_id=? AND release_id LIKE ?`, scope,
		`DELETE FROM pse_release_library WHERE source_id=? AND release_id LIKE ? AND (title_key,release_id)`, scope)
	if err != nil {
		return n, err
	}
	return n, refreshPlayable(ctx, NewStore(p.DB), keys)
}
