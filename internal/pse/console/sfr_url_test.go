package console

import (
	"strings"
	"testing"
)

func TestSFRURLValidationAndMask(t *testing.T) {
	fd := fieldByKey["PSE_SFR_URL"]
	in := "postgres://lecture:secret@db:5432/streamfusion"
	got, err := validate(fd, in, nil)
	if err != nil || got != in {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := validate(fd, "ftp://db/x", nil); err == nil {
		t.Fatal("adresse ftp acceptée")
	}
	shown := display(fd, in)
	if strings.Contains(shown, "secret") || strings.Contains(shown, "lecture") {
		t.Fatalf("secret affiché : %s", shown)
	}
	if back := restore(fd, shown, in); back != in {
		t.Fatalf("restauration : %s", back)
	}
}

func TestSFRURLAcceptsAPIAddress(t *testing.T) {
	fd := fieldByKey["PSE_SFR_URL"]
	got, err := validate(fd, "http://hote.test:8080/api/torrents/v1/", nil)
	if err != nil || got != "http://hote.test:8080/api/torrents/v1" {
		t.Fatalf("%q %v", got, err)
	}
	for _, bad := range []string{"http://u:p@hote.test/api/torrents/v1", "ftp://hote.test/x", "http:///api"} {
		if _, err := validate(fd, bad, nil); err == nil {
			t.Fatalf("adresse acceptée : %s", bad)
		}
	}
	if _, err := validate(fd, "postgresql://lecture:secret@db:5432/sf", nil); err != nil {
		t.Fatal(err)
	}
}
