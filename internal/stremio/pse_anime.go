package stremio

// PSEFirstEpisodeMapping keeps the legacy lazy-download behaviour unchanged
// while the optional detailed mapping extension is disabled.
func (s *Service) PSEFirstEpisodeMapping() bool {
	m, ok := s.animeIDs().(interface{ PSEFirstEpisodeMapping() bool })
	return ok && m.PSEFirstEpisodeMapping()
}
