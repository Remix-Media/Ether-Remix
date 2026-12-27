package app

import (
	"github.com/braedonsaunders/ether/internal/pse/requests"
	"testing"
)

func TestSeerrBookIdentity(t *testing.T) {
	b := requests.Audio{Title: "Vingt mille lieues sous les mers", Creator: "Jules Verne"}
	if !bookMatches(b, "Jules.Verne.Vingt.mille.lieues.sous.les.mers.EPUB") || bookMatches(b, "Vingt mille lieues sous les mers.EPUB") || bookMatches(b, "Jules Verne - Vingt mille lieues sous les mersantilles") {
		t.Fatal("title/author boundaries")
	}
	for _, v := range []string{`["Jules Verne"]`, `[{"name":"Jules Verne"}]`} {
		if !bookAuthor([]byte(v), b.Creator) || bookAuthor([]byte(v), "Jules") {
			t.Fatal("author format")
		}
	}
}
