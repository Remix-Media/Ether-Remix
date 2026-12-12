package resolver

func pseFirstEpisodeMapping(mapper AnimeCour) bool {
	m, ok := mapper.(interface{ PSEFirstEpisodeMapping() bool })
	return ok && m.PSEFirstEpisodeMapping()
}
