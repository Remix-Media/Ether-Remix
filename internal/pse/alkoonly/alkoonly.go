// Package alkoonly ajoute le réglage « uniquement les titres Alkodiques »,
// séparé pour les films et les séries (PSE_ALKO_ONLY_*, désactivé par défaut).
// Voir docs/pse/ALKODIQUES.fr.md.
//
// Le filtre n'agit que si la source Alkodiques est active et compte au moins
// un titre du type : une première installation ne montre pas de bibliothèque
// vide.
package alkoonly

import (
	"context"
	"database/sql"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/pse/pseenv"
)

// Settings : réglages PSE_ALKO_ONLY_*.
type Settings struct {
	Movies, Shows bool // n'afficher que les titres Alkodiques
	// SearchMovies, SearchShows : l'appliquer aussi à la recherche (défaut :
	// oui), sans effet quand le type n'est pas filtré.
	SearchMovies, SearchShows bool
}

// Load lit les réglages.
func Load() Settings {
	on := func(key string, def bool) bool {
		switch strings.ToLower(strings.TrimSpace(pseenv.Get(key))) {
		case "on", "1", "true", "yes", "oui":
			return true
		case "off", "0", "false", "no", "non":
			return false
		}
		return def
	}
	return Settings{
		Movies: on("PSE_ALKO_ONLY_MOVIES", false), Shows: on("PSE_ALKO_ONLY_SHOWS", false),
		SearchMovies: on("PSE_ALKO_ONLY_SEARCH_MOVIES", true), SearchShows: on("PSE_ALKO_ONLY_SEARCH_SHOWS", true),
	}
}

// Available : types pour lesquels la source a au moins un titre.
type Available struct{ Movies, Shows bool }

type state struct {
	s Settings
	a Available
}

var (
	mu  sync.Mutex
	cur atomic.Pointer[state]
)

func get() state {
	if p := cur.Load(); p != nil {
		return *p
	}
	return state{}
}

// Refresh relit les réglages et les titres disponibles. source indique que la
// source Alkodiques est active. En cas d'erreur de lecture, l'état précédent
// est conservé.
func Refresh(ctx context.Context, db *sql.DB, source bool) error {
	mu.Lock()
	defer mu.Unlock()
	next := state{s: Load()}
	if source && db != nil {
		for typ, has := range map[core.MediaType]*bool{core.TypeMovie: &next.a.Movies, core.TypeShow: &next.a.Shows} {
			if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pse_alko_titles a JOIN catalog_titles t ON t.key=a.title_key WHERE t.type=?)`, string(typ)).Scan(has); err != nil {
				return err
			}
		}
	}
	cur.Store(&next)
	return nil
}

// Override remplace l'état (tests) et renvoie la fonction qui le rétablit.
func Override(s Settings, a Available) (restore func()) {
	prev := cur.Load()
	cur.Store(&state{s: s, a: a})
	return func() { cur.Store(prev) }
}

// Active indique si le type est limité aux titres Alkodiques. Les saisons et
// épisodes suivent leur série.
func Active(kind core.MediaType) bool {
	st := get()
	switch kind {
	case core.TypeMovie:
		return st.s.Movies && st.a.Movies
	case core.TypeShow, core.TypeSeason, core.TypeEpisode:
		return st.s.Shows && st.a.Shows
	}
	return false
}

// SearchActive indique si la recherche du type est limitée elle aussi.
func SearchActive(kind core.MediaType) bool {
	s := get().s
	if kind == core.TypeMovie {
		return Active(kind) && s.SearchMovies
	}
	return Active(kind) && s.SearchShows
}

// Member est la condition SQL « keyCol a une source Alkodiques ».
func Member(keyCol string) string {
	return "EXISTS (SELECT 1 FROM pse_alko_titles ak WHERE ak.title_key=" + keyCol + ")"
}

// activeTypes liste les types filtrés d'une liste mélangée, au format SQL.
func activeTypes() string {
	var out []string
	for _, t := range []core.MediaType{core.TypeMovie, core.TypeShow} {
		if Active(t) {
			out = append(out, "'"+string(t)+"'")
		}
	}
	return strings.Join(out, ",")
}

// Restriction est la condition qui retire les titres sans source Alkodiques.
// keyCol et typeCol suivent frenchcat.Settings.SQL ; kind vide désigne une
// liste mélangée. Vide si rien n'est à filtrer.
func Restriction(keyCol, typeCol string, kind core.MediaType) string {
	if kind != "" {
		if !Active(kind) {
			return ""
		}
		return Member(keyCol)
	}
	types := activeTypes()
	if types == "" || typeCol == "" {
		return ""
	}
	return "(" + typeCol + " NOT IN (" + types + ") OR " + Member(keyCol) + ")"
}

// Visible montre les titres Alkodiques sous les seuils de popularité et de
// votes quand leur type est filtré ; faux : rien à changer. Pour un type, la
// condition remplace « t.browsable=1 » et Restriction doit être appliquée à la
// même requête ; pour une liste mélangée (kind vide), elle s'ajoute par OR à
// la condition d'Ether.
func Visible(keyCol string, kind core.MediaType) (string, bool) {
	if kind != "" {
		if !Active(kind) {
			return "", false
		}
		// Deux valeurs plutôt que rien : les index (type, browsable, …)
		// restent utilisables.
		return "t.browsable IN (0,1)", true
	}
	types := activeTypes()
	if types == "" {
		return "", false
	}
	return "(t.type IN (" + types + ") AND " + Member(keyCol) + ")", true
}
