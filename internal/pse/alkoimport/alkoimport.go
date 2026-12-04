// Package alkoimport importe en arrière-plan les fiches TMDB des titres
// présents dans le miroir Alkodiques et absents du catalogue, quand
// « uniquement les Alkodiques » est activé pour leur type. Voir
// docs/pse/ALKODIQUES.fr.md.
//
// Chaque fiche suit les règles d'Ether (seuils, rapprochement des fichiers) :
// ce paquet ne fait que la demander. La reprise après redémarrage est
// naturelle : une fiche écrite n'est plus candidate.
package alkoimport

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/store"
)

func init() {
	store.RegisterAfter("pse_alko_import", "pse_alko")
	store.Register("pse_alko_import", 1, `
CREATE TABLE pse_alko_import(
  kind TEXT NOT NULL,
  tmdb INTEGER NOT NULL,
  state INTEGER NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0,
  retry_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(kind, tmdb)
);`)
}

const (
	stateDone     = 1
	stateNotFound = 2
	stateError    = 3

	batchSize     = 100
	workers       = 6 // fiches demandées en même temps
	publishEvery  = 2 * time.Minute
	notFoundRetry = 30 * 24 * time.Hour
	errorRetry    = 15 * time.Minute // doublé à chaque échec, au plus errorMax
	errorMax      = 24 * time.Hour
	failuresStop  = 10 // échecs d'affilée : TMDB indisponible, on attend
	fetchTimeout  = 30 * time.Second
)

// Status est l'état affiché dans la console.
type Status struct {
	Running  bool `json:"running"`
	Pending  int  `json:"pending"`
	Imported int  `json:"imported"`
	NotFound int  `json:"notFound"`
	Failed   int  `json:"failed"`
	// Unmatched : fiches importées sans fichier retenu par les règles de Remix.
	Unmatched int    `json:"unmatched"`
	Problem   string `json:"problem,omitempty"` // tmdb, unavailable
}

// Service est la file d'import.
type Service struct {
	DB *sql.DB
	// Fetch écrit la fiche d'un titre.
	Fetch func(context.Context, core.RatingKey) error
	// Types renvoie les types à importer ; vide : rien n'est demandé.
	Types func() []core.MediaType
	// Idle attend la fin des lectures en cours.
	Idle func(context.Context) error
	// Imported signale de nouvelles fiches, à publier.
	Imported func()
	Log      *slog.Logger
	Workers  int // fiches en parallèle (défaut 6)
	// PublishEvery espace les publications pendant un passage (défaut 2m).
	PublishEvery time.Duration
	Every        time.Duration // entre deux passages sans réveil (défaut 10m)
	Now          func() time.Time

	mu      sync.Mutex
	running bool
	problem string
	wake    chan struct{}
	cancel  context.CancelFunc
	done    chan struct{}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Start lance la file.
func (s *Service) Start() {
	s.defaults()
	if s.Every == 0 {
		s.Every = 10 * time.Minute
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.wake, s.cancel, s.done = make(chan struct{}, 1), cancel, make(chan struct{})
	wake, done := s.wake, s.done
	s.mu.Unlock()
	go func() {
		defer close(done)
		// Laisser le démarrage du serveur se terminer.
		delay := time.NewTimer(time.Minute)
		defer delay.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-wake:
			case <-delay.C:
			}
			if err := s.Run(ctx); err != nil && ctx.Err() == nil && s.Log != nil {
				s.Log.Warn("import des fiches Alkodiques interrompu", "err", err)
			}
			delay.Reset(s.Every)
		}
	}()
}

// Close arrête la file.
func (s *Service) Close() {
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

// Wake demande un passage sans attendre.
func (s *Service) Wake() {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) set(running bool, problem string) {
	s.mu.Lock()
	s.running, s.problem = running, problem
	s.mu.Unlock()
}

// fileKind est la valeur de pse_alko_files.kind d'un type de titre.
func fileKind(t core.MediaType) string {
	if t == core.TypeShow {
		return "episode"
	}
	return "movie"
}

// missing sélectionne les identifiants du miroir sans fiche au catalogue.
const missing = `FROM (SELECT DISTINCT tmdb FROM pse_alko_files WHERE kind=?) f
WHERE NOT EXISTS (SELECT 1 FROM catalog_titles c WHERE c.tmdb_id=f.tmdb AND c.type=?)
AND NOT EXISTS (SELECT 1 FROM pse_alko_import i WHERE i.kind=? AND i.tmdb=f.tmdb AND i.retry_at>?)`

func (s *Service) candidates(ctx context.Context, t core.MediaType) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT f.tmdb `+missing+` ORDER BY f.tmdb DESC LIMIT ?`, fileKind(t), string(t), string(t), s.now().Unix(), batchSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Service) record(ctx context.Context, t core.MediaType, id int64, state int, retry time.Duration) error {
	attempts := 0
	if err := s.DB.QueryRowContext(ctx, `SELECT attempts FROM pse_alko_import WHERE kind=? AND tmdb=?`, string(t), id).Scan(&attempts); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var at int64
	switch state {
	case stateDone:
		// Fiche écrite sous une autre clé : ne pas la redemander en boucle.
		at = s.now().Add(errorMax).Unix()
	case stateNotFound:
		at = s.now().Add(retry).Unix()
	case stateError:
		at = s.now().Add(min(retry<<min(attempts, 10), errorMax)).Unix()
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO pse_alko_import(kind,tmdb,state,attempts,retry_at) VALUES(?,?,?,?,?)
ON CONFLICT(kind,tmdb) DO UPDATE SET state=excluded.state,attempts=excluded.attempts,retry_at=excluded.retry_at`, string(t), id, state, attempts+1, at)
	return err
}

func (s *Service) defaults() {
	if s.Workers <= 0 {
		s.Workers = workers
	}
	if s.PublishEvery <= 0 {
		s.PublishEvery = publishEvery
	}
}

// Run importe tout ce qui est à importer, puis rend la main.
func (s *Service) Run(ctx context.Context) error {
	types := s.Types()
	if len(types) == 0 {
		s.set(false, "")
		return nil
	}
	s.defaults()
	s.set(true, "")
	p := &pass{published: s.now()}
	defer func() { s.set(false, p.problem) }()
	defer s.publish(p)
	for _, t := range types {
		for {
			ids, err := s.candidates(ctx, t)
			if err != nil {
				return err
			}
			if len(ids) == 0 {
				break
			}
			// Le lot entier est traité avant de relire les candidats : une
			// fiche en cours n'est pas redemandée.
			s.batch(ctx, p, t, ids)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// Réglage changé, TMDB indisponible ou échec d'écriture : arrêt.
			if p.stop {
				return p.err
			}
		}
	}
	return nil
}

// pass est l'état d'un passage, partagé entre les ouvriers.
type pass struct {
	mu          sync.Mutex
	stop        bool
	problem     string
	err         error
	failures    int // d'affilée
	unpublished int
	published   time.Time
}

func (p *pass) stopped() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stop
}

// batch demande les fiches d'un lot, à plusieurs ; le rythme vers TMDB est
// celui du limiteur d'Ether.
func (s *Service) batch(ctx context.Context, p *pass, t core.MediaType, ids []int64) {
	queue := make(chan int64, len(ids))
	for _, id := range ids {
		queue <- id
	}
	close(queue)
	var wg sync.WaitGroup
	for range min(s.Workers, len(ids)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range queue {
				if ctx.Err() != nil || p.stopped() {
					return
				}
				s.one(ctx, p, t, id)
				if s.due(p) {
					s.publish(p)
				}
			}
		}()
	}
	wg.Wait()
}

func (s *Service) one(ctx context.Context, p *pass, t core.MediaType, id int64) {
	halt := func(problem string, err error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if !p.stop {
			p.stop, p.problem, p.err = true, problem, err
		}
	}
	if !contains(s.Types(), t) {
		halt("", nil)
		return
	}
	if s.Idle != nil && s.Idle(ctx) != nil {
		return // arrêt demandé
	}
	key := core.MovieKey(id)
	if t == core.TypeShow {
		key = core.ShowKey(id)
	}
	fctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	err := s.Fetch(fctx, key)
	cancel()
	if ctx.Err() != nil {
		return
	}
	switch {
	case err == nil:
		p.mu.Lock()
		p.failures = 0
		p.unpublished++
		p.mu.Unlock()
		err = s.record(ctx, t, id, stateDone, 0)
	case errors.Is(err, core.ErrUnsupported):
		halt("tmdb", nil)
		return
	case errors.Is(err, core.ErrNotFound):
		p.mu.Lock()
		p.failures = 0
		p.mu.Unlock()
		err = s.record(ctx, t, id, stateNotFound, notFoundRetry)
	default:
		p.mu.Lock()
		p.failures++
		down := p.failures >= failuresStop
		p.mu.Unlock()
		if down {
			halt("unavailable", err)
			return
		}
		err = s.record(ctx, t, id, stateError, errorRetry)
	}
	if err != nil && ctx.Err() == nil {
		halt("", err)
	}
}

// due indique qu'une publication est à faire. Elle reconstruit la liste
// entière : elle est espacée dans le temps et non comptée en fiches.
func (s *Service) due(p *pass) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return s.now().Sub(p.published) >= s.PublishEvery
}

func (s *Service) publish(p *pass) {
	p.mu.Lock()
	n := p.unpublished
	p.unpublished, p.published = 0, s.now()
	p.mu.Unlock()
	if n > 0 && s.Imported != nil {
		s.Imported()
	}
}

func contains(types []core.MediaType, t core.MediaType) bool {
	for _, v := range types {
		if v == t {
			return true
		}
	}
	return false
}

// Status compte l'avancement, pour les types activés.
func (s *Service) Status(ctx context.Context) (Status, error) {
	s.mu.Lock()
	out := Status{Running: s.running, Problem: s.problem}
	s.mu.Unlock()
	for _, t := range s.Types() {
		var pending, imported, notFound, failed, unmatched int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) `+missing, fileKind(t), string(t), string(t), s.now().Unix()).Scan(&pending); err != nil {
			return out, err
		}
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN state=1 THEN 1 ELSE 0 END),0),COALESCE(SUM(CASE WHEN state=2 THEN 1 ELSE 0 END),0),COALESCE(SUM(CASE WHEN state=3 THEN 1 ELSE 0 END),0) FROM pse_alko_import WHERE kind=?`, string(t)).Scan(&imported, &notFound, &failed); err != nil {
			return out, err
		}
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM pse_alko_import i JOIN catalog_titles c ON c.tmdb_id=i.tmdb AND c.type=i.kind
WHERE i.kind=? AND i.state=1 AND NOT EXISTS (SELECT 1 FROM pse_alko_titles a WHERE a.title_key=c.key)`, string(t)).Scan(&unmatched); err != nil {
			return out, err
		}
		out.Pending += pending
		out.Imported += imported
		out.NotFound += notFound
		out.Failed += failed
		out.Unmatched += unmatched
	}
	return out, nil
}
