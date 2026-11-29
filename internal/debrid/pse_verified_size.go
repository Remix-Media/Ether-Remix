package debrid

// verifiedSizeSlack borne l'écart accepté entre la taille du catalogue
// Alkodiques et celle qu'AllDebrid renvoie au déverrouillage. Sans
// MediaInfo, le catalogue déduit la taille de Gio arrondis à deux
// décimales (±0,005 Gio ≈ 5,4 Mo) ; 16 Mio ou 1 % couvrent cet arrondi
// sans accepter un autre fichier.
const verifiedSizeSlack = 16 << 20

// verifiedFileSize renvoie la taille à retenir pour un fichier vérifié
// après un déverrouillage : la taille exacte d'AllDebrid quand elle reste
// dans l'arrondi du catalogue, sinon la taille enregistrée, que le contrôle
// d'intégrité du lecteur rejettera comme avant.
func (s *Service) verifiedFileSize(p Payload, dl DirectLink) int64 {
	if !p.VerifiedFile || dl.Size <= 0 || dl.Size == p.Size {
		return p.Size
	}
	gap := dl.Size - p.Size
	if gap < 0 {
		gap = -gap
	}
	if gap > max(int64(verifiedSizeSlack), p.Size/100) {
		s.log.Warn("debrid verified file size differs from catalogue", "release", p.Release, "catalogue", p.Size, "provider", dl.Size)
		return p.Size
	}
	s.log.Debug("debrid verified file size corrected", "release", p.Release, "catalogue", p.Size, "provider", dl.Size)
	return dl.Size
}
