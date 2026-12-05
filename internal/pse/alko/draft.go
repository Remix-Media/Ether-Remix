package alko

import "strings"

// Draft applique aux réglages effectifs une saisie pas encore enregistrée
// (assistant de première configuration). La clé effective n'est reprise que
// pour l'adresse effective : elle n'est jamais envoyée à une autre adresse.
func (s Settings) Draft(url, key string) Settings {
	url = strings.TrimRight(strings.TrimSpace(url), "/")
	key = strings.TrimSpace(key)
	if url == "" {
		url = s.URL
	}
	if key == "" && url != s.URL {
		s.Key = ""
	}
	if key != "" {
		s.Key = key
	}
	s.URL = url
	return s
}
