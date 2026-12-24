package langtag

import "testing"

func TestTrackRoleFrenchLabels(t *testing.T) {
	for title, want := range map[string]string{
		"AD (French)":                  RoleDescription,
		"AD (English)":                 RoleDescription,
		"Français AD":                  RoleDescription,
		"VFF AD 5.1":                   RoleDescription,
		"VFF-AD":                       RoleDescription,
		"French [ad]":                  RoleDescription,
		"Audiodescription":             RoleDescription,
		"Français (audio-description)": RoleDescription,
		"VF malvoyants":                RoleDescription,
		"Commentaires du réalisateur":  RoleCommentary,
		"Commentaire audio":            RoleCommentary,
		"French (VFF)":                 RoleMain,
		"French (VFQ)":                 RoleMain,
		"Adaptation française":         RoleMain,
		"HEAD":                         RoleMain,
		"Canada":                       RoleMain,
		"DTS-HD MA 5.1":                RoleMain,
	} {
		if got := TrackRole(title, nil, nil); got != want {
			t.Errorf("TrackRole(%q) = %q, attendu %q", title, got, want)
		}
	}
}
