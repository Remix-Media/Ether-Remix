package trashrules

import "testing"

func TestDubOrigin(t *testing.T) {
	for name, want := range map[string]struct{ quebec, france bool }{
		"Film.2026.MULTi.VFQ.2160p.WEB.H265-GRP":   {quebec: true},
		"Film 2026 VQ 1080p WEB H264-GRP":          {quebec: true},
		"Film.2026.MULTi.CAN.1080p.WEB":            {quebec: true},
		"Film.2026.MULTi-CA.1080p.WEB":             {quebec: true},
		"Film.2026.FR-CA.1080p.WEB":                {quebec: true},
		"Film_2026_MULTi_VFQ_1080p_WEB":            {quebec: true},
		"Film.2026.MULTi.FRENCH.VFQ.1080p.WEB":     {quebec: true},
		"Film.2026.MULTi.VFQ.VFQ.1080p.WEB":        {quebec: true},
		"Film.2026.MULTi.VFF.1080p.WEB":            {france: true},
		"Film.2026.TRUEFRENCH.1080p.WEB":           {france: true},
		"Film.2026.MULTi.VF2.1080p.WEB":            {france: true},
		"Film.2026.MULTi.VFF.VFQ.1080p.WEB":        {france: true},
		"Film.2026.MULTi.TRUEFRENCH.VFQ.1080p.WEB": {france: true},
		"Film_(1996)_MULTi_VFI_2160p_BluRay":       {france: true},
		"Film.2026.FRENCH.1080p.WEB":               {},
		"Film.2026.MULTi.1080p.WEB":                {},
		"Film.2026.MULTi.FRENCH.1080p.WEB":         {},
		"Film.2026.VOSTFR.1080p.WEB":               {},
		"Film.2026.1080p.CAM.x264":                 {},
	} {
		if q, f := Quebec(name), France(name); q != want.quebec || f != want.france {
			t.Errorf("%s : québécois %v, France %v", name, q, f)
		}
	}
}

func TestCompileRefusesABrokenList(t *testing.T) {
	for _, raw := range []string{`{`, `[{"name":"VFQ","specifications":[{"fields":{"value":"("}}]}]`, `[{"name":"VFQ","specifications":[{"fields":{}}]}]`} {
		if _, err := compile([]byte(raw)); err == nil {
			t.Errorf("liste acceptée : %s", raw)
		}
	}
}
