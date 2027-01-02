// Paquet sfrapi lit l'API des torrents de StreamFusion Reborn
// (/api/torrents/v1) : état, liste des titres et recherche.
package sfrapi

// Perimetre choisit les catégories lues, en plus des torrents publics.
// Chaque option exige son autorisation côté StreamFusion.
type Perimetre struct {
	Prives   bool
	Inconnus bool
}

// Etat est la réponse de GET /etat.
type Etat struct {
	FiltresTitres        bool     `json:"filtres_titres,omitempty"`
	Version              int      `json:"version"`
	Revision             string   `json:"revision"`
	Maj                  int64    `json:"maj"`
	Categories           []string `json:"categories"`
	CategoriesAutorisees []string `json:"categories_autorisees"`
	JournalActif         bool     `json:"journal_actif"`
	Langues              []string `json:"langues"`
}

// Langues compte les releases d'un titre par langue.
type Langues struct {
	FR     int `json:"fr"`
	Multi  int `json:"multi"`
	VostFR int `json:"vostfr"`
}

// FiltresTitres demande un décompte supplémentaire sur les mêmes versions.
type FiltresTitres struct {
	HauteurMin int      `json:"hauteur_min,omitempty"`
	HauteurMax int      `json:"hauteur_max,omitempty"`
	Codecs     []string `json:"codecs_video,omitempty"`
	Langues    []string `json:"langues,omitempty"`
	EnCache    bool     `json:"en_cache,omitempty"`
}

type Selection struct {
	Releases        int   `json:"releases"`
	ExpirationCache int64 `json:"expiration_cache,omitempty"`
}

// Titre est une ligne de POST /titres.
type Titre struct {
	Selection *Selection `json:"selection,omitempty"`
	TMDBID    int        `json:"tmdb_id"`
	MediaType string     `json:"media_type"`
	Releases  int        `json:"releases"`
	Langues   Langues    `json:"langues"`
	Saisons   []int      `json:"saisons"`
	Maj       int64      `json:"maj"`
}

// PageTitres est une page de titres ; Suivant est nil à la fin du parcours.
type PageTitres struct {
	Elements []Titre
	Suivant  *string
}

// Release est un torrent renvoyé par la recherche.
type Release struct {
	ID              string   `json:"id"`
	Confidentialite string   `json:"confidentialite"`
	RawTitle        string   `json:"raw_title"`
	Size            int64    `json:"size"`
	InfoHash        string   `json:"info_hash"`
	TMDBID          int      `json:"tmdb_id"`
	TMDBMediaType   string   `json:"tmdb_media_type"`
	Seasons         []int    `json:"seasons"`
	Episodes        []int    `json:"episodes"`
	Languages       []string `json:"languages"`
	CreatedAt       int64    `json:"created_at"`
	UpdatedAt       int64    `json:"updated_at"`
}

// Recherche est le corps de POST /recherche. Limite 0 : valeur par défaut du
// serveur ; Saison, Episode et Apres nil sont omis.
type Recherche struct {
	TMDBID    int     `json:"tmdb_id"`
	MediaType string  `json:"media_type"`
	Saison    *int    `json:"saison,omitempty"`
	Episode   *int    `json:"episode,omitempty"`
	Limite    int     `json:"limite,omitempty"`
	Apres     *string `json:"apres"`
}

// PageReleases est une page de résultats ; Suivant est nil à la fin.
type PageReleases struct {
	Elements []Release
	Suivant  *string
}
