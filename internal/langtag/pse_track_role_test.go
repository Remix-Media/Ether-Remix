package langtag

import "testing"

func TestTrackRoleFrenchLabels(t *testing.T) {
	for title, want := range map[string]string{
		"Français sans audiodescription (AD)":          RoleMain,
		"Français sans audiodescription [AD]":          RoleMain,
		"Français sans commentaires (AD)":              RoleDescription,
		"Français sans commentaires [AD]":              RoleDescription,
		"VFF sans commentaire - AD":                    RoleDescription,
		"VF sans AD (commentaires)":                    RoleCommentary,
		"VF sans commentaire ni audiodescription (AD)": RoleMain,
		"AD (French)":                          RoleDescription,
		"AD (English)":                         RoleDescription,
		"Français AD":                          RoleDescription,
		"VFF AD 5.1":                           RoleDescription,
		"VFF-AD":                               RoleDescription,
		"French [ad]":                          RoleDescription,
		"Audiodescription":                     RoleDescription,
		"Français (audio-description)":         RoleDescription,
		"VF malvoyants":                        RoleDescription,
		"Commentaires du réalisateur":          RoleCommentary,
		"Commentaire audio":                    RoleCommentary,
		"French (VFF) - sans commentaires":     RoleMain,
		"French (VFF) - sans audiodescription": RoleMain,
		"Français SANS AUDIO-DESCRIPTION":      RoleMain,
		"VFF sans audio description":           RoleMain,
		"Français sans [ad]":                   RoleMain,
		"VF sans AD ni commentaires":           RoleMain,
		"AD (French) sans commentaires":        RoleDescription,
		"sans audiodescription - commentaire du réalisateur": RoleCommentary,
		"ad":                   RoleMain,
		"ÉAD":                  RoleMain,
		"VF malvoyantes":       RoleDescription,
		"French (VFF)":         RoleMain,
		"French (VFQ)":         RoleMain,
		"Adaptation française": RoleMain,
		"HEAD":                 RoleMain,
		"Canada":               RoleMain,
		"DTS-HD MA 5.1":        RoleMain,
	} {
		if got := TrackRole(title, nil, nil); got != want {
			t.Errorf("TrackRole(%q) = %q, attendu %q", title, got, want)
		}
	}
}

func TestTrackRoleDispositionOverridesTitle(t *testing.T) {
	enabled := true
	if got := TrackRole("VF sans commentaires", &enabled, nil); got != RoleCommentary {
		t.Errorf("commentary = %q", got)
	}
	if got := TrackRole("VF sans audiodescription", nil, &enabled); got != RoleDescription {
		t.Errorf("visualImpaired = %q", got)
	}
}
