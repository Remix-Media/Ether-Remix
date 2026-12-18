package config

import "testing"

func TestRemuxDBGenerationSurvivesToggle(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{true, false, true} {
		if err := s.Update(func(c *Config) error { c.RemuxDB = RemuxDB{Enabled: true, PersistentCache: on}; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Read().RemuxDB.CacheGeneration; got != 1 {
		t.Fatalf("generation after toggle = %d", got)
	}
}
