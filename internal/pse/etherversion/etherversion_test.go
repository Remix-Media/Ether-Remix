package etherversion

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"testing"
	"testing/fstest"
	"time"

	"github.com/braedonsaunders/ether/internal/updater"
	"github.com/braedonsaunders/ether/internal/veladist"
	releasenotes "github.com/braedonsaunders/ether/release-notes"
)

func TestLatest(t *testing.T) {
	fsys := fstest.MapFS{
		"v0.3.9.md":        {},
		"v0.3.28.md":       {},
		"v0.3.10.md":       {},
		"v0.4.0-beta.1.md": {},
		"vnext.md":         {},
		"notes.go":         {},
	}
	if got := Latest(fsys); got != "0.3.28" {
		t.Fatalf("Latest = %q, want 0.3.28", got)
	}
	if got := Latest(fstest.MapFS{}); got != "" {
		t.Fatalf("Latest(empty) = %q", got)
	}
}

func TestEmbeddedNotes(t *testing.T) {
	latest := Latest(releasenotes.Files())
	if latest == "" || releasenotes.ForVersion(latest) == "" {
		t.Fatalf("no stable release notes embedded (%q)", latest)
	}
	if n, err := updater.CompareVersions("0.3.13", latest); err != nil || n > 0 {
		t.Fatalf("integrated Ether version %s older than 0.3.13 (%v)", latest, err)
	}
}

// Vela compares its minimum Ether version with the integrated Ether release,
// not with the Remix Docker release number.
func TestVelaCompatibility(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("x"))
	asset := veladist.Asset{Bytes: 1, SHA256: hex.EncodeToString(sum[:])}
	dirty, protocol := false, 0
	for _, tc := range []struct {
		name, minimum string
		accept        bool
	}{
		{"current stable client", "0.3.13", true},
		{"client requiring a future Ether release", "999.0.0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			release := veladist.Release{SchemaVersion: 1, Kind: "vela-release", Channel: "stable", Version: "0.1.42", PublishedAt: time.Now().Add(-time.Hour), ExpiresAt: time.Now().Add(time.Hour), SourceRevision: "revision", SourceDirty: &dirty, MinimumEtherVersion: tc.minimum, Archive: asset, Manifest: asset}
			release.Protocol.MinInclusive = &protocol
			release.Protocol.MaxInclusive = &protocol
			raw, err := json.Marshal(release)
			if err != nil {
				t.Fatal(err)
			}
			sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, raw))
			_, err = veladist.Verify(raw, []byte(sig), []ed25519.PublicKey{pub}, Latest(releasenotes.Files()), "", time.Now())
			if (err == nil) != tc.accept {
				t.Fatalf("minimum Ether version %s: %v", tc.minimum, err)
			}
		})
	}
}
