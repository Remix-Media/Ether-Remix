package nuvio

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"
)

const testBase = "https://ether.example/stremio/"

func addonURLs(f *fakeNuvio) []string {
	var out []string
	for _, a := range f.addons {
		u := strings.TrimPrefix(a["url"].(string), testBase)
		if a["enabled"] == false {
			u += " (off)"
		}
		out = append(out, u)
	}
	return out
}

// Chaque addon s'active et se coupe sans toucher à l'autre ni aux addons tiers.
func TestAddonsAreIndependent(t *testing.T) {
	opts := func(s string) *string { return &s }
	const other = "https://aio.example/x/manifest.json"
	for name, c := range map[string]struct {
		before []string
		change AddonChange
		want   []string
	}{
		"fichiers, rien d'installé":           {[]string{other}, AddonChange{Part: PartFiles, On: true, URL: testBase + "grant7/manifest.json"}, []string{other, "grant7/fichiers/manifest.json"}},
		"catalogues à côté":                   {[]string{"grant7/fichiers/o/compact-3", other}, AddonChange{Part: PartCatalogs, On: true}, []string{"grant7/fichiers/o/compact-3", other, "grant7/catalogues/manifest.json"}},
		"affichage des fichiers":              {[]string{"grant7/fichiers", "grant7/catalogues"}, AddonChange{Part: PartFiles, On: true, Options: opts("compact-3")}, []string{"grant7/fichiers/o/compact-3/manifest.json", "grant7/catalogues"}},
		"couper les fichiers":                 {[]string{"grant7/fichiers", other, "grant7/catalogues"}, AddonChange{Part: PartFiles}, []string{other, "grant7/catalogues"}},
		"couper les catalogues":               {[]string{"grant7/fichiers", other, "grant7/catalogues"}, AddonChange{Part: PartCatalogs}, []string{"grant7/fichiers", other}},
		"lien complet sans catalogue":         {[]string{"grant7/o/compact-3", other}, AddonChange{Part: PartCatalogs}, []string{"grant7/fichiers/o/compact-3/manifest.json", other}},
		"lien complet sans fichiers":          {[]string{other, "grant7"}, AddonChange{Part: PartFiles}, []string{other, "grant7/catalogues/manifest.json"}},
		"lien complet, affichage":             {[]string{"grant7", other}, AddonChange{Part: PartFiles, On: true, Options: opts("compact-3")}, []string{"grant7/catalogues/manifest.json", "grant7/fichiers/o/compact-3/manifest.json", other}},
		"désactivé dans Nuvio":                {[]string{"grant7/fichiers (off)", "grant7/catalogues (off)"}, AddonChange{Part: PartFiles, On: true}, []string{"grant7/fichiers/manifest.json", "grant7/catalogues (off)"}},
		"autre spectateur et révoqué":         {[]string{"grant8", "revoque"}, AddonChange{Part: PartFiles, On: true, URL: testBase + "grant7/manifest.json"}, []string{"grant8", "grant7/fichiers/manifest.json"}},
		"lien complet coupé, fichiers actifs": {[]string{"grant7/o/compact-3 (off)", "grant7/fichiers/o/detaille-3"}, AddonChange{Part: PartCatalogs, On: true}, []string{"grant7/catalogues/manifest.json", "grant7/fichiers/o/detaille-3"}},
		"options du premier lien":             {[]string{other}, AddonChange{Part: PartFiles, On: true, URL: testBase + "grant7/fichiers/o/compact-3"}, []string{other, "grant7/fichiers/o/compact-3/manifest.json"}},
		"rien à couper":                       {[]string{other}, AddonChange{Part: PartFiles}, []string{other}},
	} {
		f := newFake(t)
		s, _ := newService(t, f)
		link(t, s, f)
		for i, raw := range c.before {
			u, off := strings.CutSuffix(raw, " (off)")
			if !strings.HasPrefix(u, "https://") {
				u = testBase + u
			}
			f.addons = append(f.addons, map[string]any{"url": u, "name": addonName, "enabled": !off, "sort_order": float64(i), "custom": "x"})
		}
		st, err := s.SetAddon(context.Background(), 7, c.change, "console.lan")
		if err != nil {
			t.Errorf("%s : %v", name, err)
			continue
		}
		if got := addonURLs(f); !slices.Equal(got, c.want) {
			t.Errorf("%s :\n %v\nattendu\n %v", name, got, c.want)
		}
		if on := map[string]bool{PartFiles: st.Files, PartCatalogs: st.Catalogs}[c.change.Part]; on != c.change.On {
			t.Errorf("%s : état %+v", name, st)
		}
		if again, err := s.Addons(context.Background(), 7, "console.lan"); err != nil || again != st {
			t.Errorf("%s : relu %+v, renvoyé %+v (%v)", name, again, st, err)
		}
	}
}

func TestSetAddonRefusesForeignLinks(t *testing.T) {
	f := newFake(t)
	s, _ := newService(t, f)
	link(t, s, f)
	for _, bad := range []string{
		"",                                         // aucun lien connu
		"http://ether.example/stremio/grant7",      // pas https
		testBase + "grant8/manifest.json",          // autre spectateur
		"https://evil.example/stremio/grant7",      // hôte tiers
		"https://a:b@ether.example/stremio/grant7", // identifiants dans l'adresse
		testBase + "inconnu/manifest.json",         // jeton inconnu
		testBase + "grant7/stream/movie/tt1",       // pas un lien d'addon
	} {
		if _, err := s.SetAddon(context.Background(), 7, AddonChange{Part: PartFiles, On: true, URL: bad}, "console.lan"); !isUserError(err) {
			t.Errorf("accepté : %s (%v)", bad, err)
		}
	}
	f.shared = true // les addons viennent du profil principal
	st, err := s.Addons(context.Background(), 7, "console.lan")
	if err != nil || !st.Shared {
		t.Fatalf("%+v %v", st, err)
	}
	if _, err := s.SetAddon(context.Background(), 7, AddonChange{Part: PartFiles, On: true, URL: testBase + "grant7"}, "console.lan"); !isUserError(err) {
		t.Fatalf("profil partagé : %v", err)
	}
	if f.count("sync_push_addons") != 0 {
		t.Fatal("envoi malgré le refus")
	}
}

// Couper les catalogues retire les collections d'Ether et rend les rangées ; en
// cas d'échec, l'addon reste en place. Les fichiers n'y touchent jamais.
func TestDisablingCatalogsRemovesOwnCollections(t *testing.T) {
	f := newFake(t)
	s, _ := newService(t, f)
	link(t, s, f)
	ctx := context.Background()
	f.addons = []map[string]any{{"url": testBase + "grant7/fichiers", "enabled": true}, {"url": testBase + "grant7/catalogues", "enabled": true}}
	f.collections = []any{map[string]any{"id": "perso", "title": "Mes films"}}
	s.Rows = func(context.Context, int64) ([]Row, error) {
		return []Row{{Type: "movie", ID: "a", Tile: "A", Collection: "Genres"}}, nil
	}
	if _, err := s.PublishCollections(ctx, 7, "console.lan"); err != nil || len(f.collections) != 2 {
		t.Fatal(err, f.collections)
	}
	if _, err := s.SetAddon(ctx, 7, AddonChange{Part: PartFiles}, "console.lan"); err != nil || len(f.collections) != 2 {
		t.Fatal(err, f.collections)
	}
	f.failCollections = true
	if _, err := s.SetAddon(ctx, 7, AddonChange{Part: PartCatalogs}, "console.lan"); err == nil || len(f.addons) != 1 {
		t.Fatal(err, f.addons)
	}
	f.failCollections = false
	if _, err := s.SetAddon(ctx, 7, AddonChange{Part: PartCatalogs}, "console.lan"); err != nil {
		t.Fatal(err)
	}
	row := f.home["items"].([]any)[0].(map[string]any)
	if len(f.addons) != 0 || len(f.collections) != 1 || f.collections[0].(map[string]any)["id"] != "perso" || row["enabled"] != true {
		t.Fatalf("%v %v %v", f.addons, f.collections, f.home)
	}
}

// Un ancien lien en http n'est jamais repris : le nouveau lien https le remplace.
func TestPlainHTTPLinkIsNotReused(t *testing.T) {
	f := newFake(t)
	s, _ := newService(t, f)
	link(t, s, f)
	ctx := context.Background()
	f.addons = []map[string]any{{"url": "http://ether.example/stremio/grant7", "enabled": true}}
	if st, err := s.Addons(ctx, 7, "console.lan"); err != nil || st.Installed || !st.Files {
		t.Fatalf("%+v %v", st, err)
	}
	if _, err := s.SetAddon(ctx, 7, AddonChange{Part: PartFiles}, "console.lan"); !isUserError(err) {
		t.Fatalf("coupure ignorée : %v", err)
	}
	c := AddonChange{Part: PartFiles, On: true}
	if _, err := s.SetAddon(ctx, 7, c, "console.lan"); !isUserError(err) {
		t.Fatalf("lien en clair repris : %v", err)
	}
	c.URL = testBase + "grant7"
	if _, err := s.SetAddon(ctx, 7, c, "console.lan"); err != nil {
		t.Fatal(err)
	}
	if got := addonURLs(f); !slices.Equal(got, []string{"grant7/catalogues/manifest.json", "grant7/fichiers/manifest.json"}) {
		t.Fatal(got)
	}
}

func TestErrorsNeverCarryAddresses(t *testing.T) {
	got := addressRe.ReplaceAllString(`{"details":"Failing row contains (4, https://ether.example/stremio/secret/fichiers, x)"}`, "[adresse]")
	if strings.Contains(got, "secret") || !strings.Contains(got, "Failing row") {
		t.Fatal(got)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Deux changements simultanés partent chacun de l'état laissé par l'autre.
func TestConcurrentAddonChangesAreKept(t *testing.T) {
	f := newFake(t)
	s, _ := newService(t, f)
	link(t, s, f)
	s.Client.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		resp, err := http.DefaultTransport.RoundTrip(r)
		if strings.HasSuffix(r.URL.Path, "/rest/v1/addons") {
			time.Sleep(50 * time.Millisecond) // l'autre demande a le temps de lire
		}
		return resp, err
	})}
	var wg sync.WaitGroup
	for _, part := range []string{PartFiles, PartCatalogs} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.SetAddon(context.Background(), 7, AddonChange{Part: part, On: true, URL: testBase + "grant7"}, "console.lan"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := addonURLs(f); len(got) != 2 {
		t.Fatalf("changement perdu : %v", got)
	}
}

// Un choix fait sur un autre profil que le profil relié n'est pas appliqué.
func TestSetAddonRefusesAnotherProfile(t *testing.T) {
	f := newFake(t)
	s, _ := newService(t, f)
	link(t, s, f)
	if _, err := s.SetAddon(context.Background(), 7, AddonChange{Part: PartFiles, On: true, URL: testBase + "grant7", Profile: 99}, "console.lan"); !isUserError(err) || len(f.addons) != 0 {
		t.Fatal(err, f.addons)
	}
}

// Une réponse coupée ne vaut pas « aucune collection » : rien n'est remplacé.
func TestTruncatedReadNeverReplacesCollections(t *testing.T) {
	for _, cut := range []string{"sync_pull_collections", "sync_pull_home_catalog_settings"} {
		f := newFake(t)
		s, _ := newService(t, f)
		link(t, s, f)
		f.addons = []map[string]any{{"url": testBase + "grant7/catalogues", "enabled": true}}
		f.collections = []any{map[string]any{"id": "perso"}}
		s.Rows = func(context.Context, int64) ([]Row, error) {
			return []Row{{Type: "movie", ID: "a", Tile: "A", Collection: "Genres"}}, nil
		}
		s.Client.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			resp, err := http.DefaultTransport.RoundTrip(r)
			if err == nil && strings.HasSuffix(r.URL.Path, cut) {
				resp.Body.Close()
				resp.Body = io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))
			}
			return resp, err
		})}
		if _, err := s.PublishCollections(context.Background(), 7, "console.lan"); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("%s : %v", cut, err)
		}
		if f.count("sync_push_collections")+f.count("sync_push_home_catalog_settings") != 0 {
			t.Errorf("%s : envoi après une lecture incomplète", cut)
		}
	}
}

// Enregistrer et envoyer se font d'un seul tenant : un changement de profil
// demandé pendant l'envoi attend, et un autre profil que celui affiché est refusé.
func TestArrangeKeepsItsProfile(t *testing.T) {
	f := newFake(t)
	s, _ := newService(t, f)
	link(t, s, f)
	ctx := context.Background()
	f.addons = []map[string]any{{"url": testBase + "grant7/catalogues", "enabled": true}}
	chosen := make(chan error, 1)
	var once sync.Once
	s.Rows = func(context.Context, int64) ([]Row, error) {
		once.Do(func() { // l'enregistrement a commencé
			go func() { _, err := s.Choose(ctx, 7, 1, true, true); chosen <- err }()
			time.Sleep(100 * time.Millisecond)
		})
		return []Row{{Type: "movie", ID: "a", Tile: "A"}}, nil
	}
	places := []Row{{Type: "movie", ID: "a", Collection: "Genres"}}
	if _, err := s.Arrange(ctx, 7, 4, places, "console.lan"); err != nil {
		t.Fatal(err)
	}
	if err := <-chosen; err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	for path, calls := range f.calls {
		if strings.HasSuffix(path, "sync_push_collections") && calls[0]["p_profile_id"] != float64(4) {
			t.Errorf("envoyé au profil %v", calls[0]["p_profile_id"])
		}
	}
	f.mu.Unlock()
	if _, err := s.Arrange(ctx, 7, 4, places, "console.lan"); !errors.Is(err, errProfileChanged) || f.count("sync_push_collections") != 1 {
		t.Fatal(err, f.count("sync_push_collections"))
	}
}
