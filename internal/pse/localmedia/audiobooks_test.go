package localmedia

import (
	"testing"
)

func TestAudiobookGroupingAndOrdering(t *testing.T) {
	files := []File{
		{ID: 1, Path: "Livre/10.mp3", Name: "10", Album: "Livre"},
		{ID: 2, Path: "Livre/2.mp3", Name: "2", Album: "Livre"},
		{ID: 3, Path: "Livre/1.mp3", Name: "1", Album: "Livre"},
		{ID: 4, Path: "Autre/1.mp3", Name: "Autre", Album: "Livre"},
		{ID: 5, Path: "Intégrale.m4b", Name: "Intégrale", Album: "Racine"},
		{ID: 6, Path: "Roman.m4b", Name: "Roman", Album: "Racine"},
	}
	items := AudiobookItems(files)
	books := 0
	order := []string{}
	var parent string
	for _, it := range items {
		if it.Level == "book" {
			books++
			if it.ChildCount == 3 {
				parent = it.ID
			}
		}
	}
	for _, it := range items {
		if it.ParentID == parent {
			order = append(order, it.Title)
		}
	}
	if books != 4 || len(order) != 3 || order[0] != "1" || order[1] != "2" || order[2] != "10" {
		t.Fatalf("books %d order %v", books, order)
	}
	files[0].Album = "Métadonnées corrigées"
	again := AudiobookItems(files)
	for i := range items {
		if again[i].ID != items[i].ID {
			t.Fatal("metadata changed stable identity")
		}
	}
}
