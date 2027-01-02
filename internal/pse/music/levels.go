package music

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/mediaproc"
)

// Niveaux sonores réels d'un titre, pour la forme d'onde de Plexamp. Le titre
// est relu une fois par le relais habituel et décodé par FFmpeg. Seule
// l'énergie par fenêtre est gardée.
const (
	levelRate    = 8000
	levelWindow  = levelRate / 20 // 50 ms
	levelFloor   = -70.0
	levelTimeout = 90 * time.Second
	maxLevels    = 4096
)

var (
	errNoLevels = errors.New("music: niveaux sonores indisponibles")
	// levelSlots borne les mesures simultanées.
	levelSlots = make(chan struct{}, 2)
)

// trackLevels rend n niveaux en dB, mesurés sur tout le titre.
func (s *Server) trackLevels(ctx context.Context, id int64, n int) ([]float64, error) {
	energy, err := memoizedFor(ctx, s.levels, strconv.FormatInt(id, 10), s.clock(), func() ([]float32, error) {
		// Une mesure déjà lancée peut servir à une relance du client. Ne garder
		// que le spectateur, sans identité de lecture ni droit de téléchargement.
		viewer := withMusicViewer(context.Background(), core.CatalogViewerID(ctx))
		work, cancel := context.WithTimeout(core.WithBackgroundAnalysis(viewer), levelTimeout)
		defer cancel()
		select {
		case levelSlots <- struct{}{}:
			defer func() { <-levelSlots }()
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-work.Done():
			return nil, work.Err()
		}
		return s.measureLevels(WithCachedOnly(core.WithoutOnDemandStreams(work)), id)
	})
	if err != nil {
		return nil, err
	}
	return resampleLevels(energy, n), nil
}

func (s *Server) measureLevels(ctx context.Context, id int64) ([]float32, error) {
	if s.o.Source == nil || s.o.FFmpeg == nil {
		return nil, errNoLevels
	}
	ffmpeg := s.o.FFmpeg()
	if ffmpeg == "" {
		return nil, errNoLevels
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	if err != nil {
		return nil, err
	}
	// FFmpeg ne peut lire que le flux du relais, y compris si la source
	// renvoie une liste de lecture qui référence d'autres fichiers.
	cmd := mediaproc.CommandContext(ctx, levelTimeout, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-nostdin", "-xerror", "-protocol_whitelist", "pipe",
		"-i", "pipe:0", "-map", "0:a:0", "-ac", "1", "-ar", strconv.Itoa(levelRate), "-f", "s16le", "pipe:1")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	relay := make(chan error, 1)
	go func() {
		w := &levelSink{w: in, h: http.Header{}}
		err := s.relayAudio(w, r, id)
		in.Close()
		if err == nil && !w.complete() {
			err = errNoLevels
		}
		relay <- err
	}()
	energy, readErr := windowEnergy(out)
	if readErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	cancel() // arrêter aussi la source si le décodeur s'est arrêté en avance
	if err := errors.Join(<-relay, readErr, waitErr); err != nil {
		return nil, err
	}
	if len(energy) == 0 {
		return nil, errNoLevels
	}
	// Les enregistrements longs ne doivent pas faire grossir le cache
	// au-delà de 64 Kio par entrée. Conserver la puissance avant conversion.
	if cap(energy) > 4*maxLevels {
		compact := make([]float32, min(len(energy), 4*maxLevels))
		for i := range compact {
			compact[i] = float32(meanEnergy(energy, i, len(compact)))
		}
		return compact, nil
	}
	return energy, nil
}

// windowEnergy rend l'énergie moyenne (0 à 1) de chaque fenêtre de 50 ms.
func windowEnergy(r io.Reader) ([]float32, error) {
	br := bufio.NewReaderSize(r, 64<<10)
	var energy []float32
	buf := make([]byte, levelWindow*2)
	for {
		n, err := io.ReadFull(br, buf)
		if samples := n / 2; samples > 0 {
			var sum float64
			for i := range samples {
				v := float64(int16(binary.LittleEndian.Uint16(buf[2*i:]))) / 32768
				sum += v * v
			}
			energy = append(energy, float32(sum/float64(samples)))
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return energy, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func meanEnergy(energy []float32, i, n int) float64 {
	from := int(int64(i) * int64(len(energy)) / int64(n))
	to := max(int(int64(i+1)*int64(len(energy))/int64(n)), from+1)
	var sum float64
	for _, e := range energy[from:to] {
		sum += float64(e)
	}
	return sum / float64(to-from)
}

func resampleLevels(energy []float32, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		db := levelFloor
		if power := meanEnergy(energy, i, n); power > 0 {
			db = max(10*math.Log10(power), levelFloor)
		}
		out[i] = math.Round(db*10) / 10
	}
	return out
}

// levelSink reçoit le relais audio à la place d'un client.
type levelSink struct {
	w      io.Writer
	h      http.Header
	status int
	n      int64
}

// Une demande sans Range doit fournir le titre entier pour alimenter le cache.
func (l *levelSink) complete() bool {
	if l.status != http.StatusOK || l.n == 0 {
		return false
	}
	want, err := strconv.ParseInt(l.h.Get("Content-Length"), 10, 64)
	return err != nil || l.n == want
}

func (l *levelSink) Header() http.Header { return l.h }
func (l *levelSink) WriteHeader(c int) {
	if l.status == 0 {
		l.status = c
	}
}
func (l *levelSink) Write(b []byte) (int, error) {
	if l.status == 0 {
		l.WriteHeader(http.StatusOK)
	}
	if l.status != http.StatusOK {
		return 0, errNoLevels
	}
	n, err := l.w.Write(b)
	l.n += int64(n)
	if err != nil {
		l.status = http.StatusBadGateway
	}
	return n, err
}
