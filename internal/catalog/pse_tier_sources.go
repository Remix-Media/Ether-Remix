package catalog

// Adaptation Remix de la conservation du catalogue Ether. Les exceptions
// explicites de langue restent des intentions du propriétaire. Les index de
// releases et compteurs sont dérivés : ils ne doivent pas retenir à eux seuls
// tous les titres automatiquement parcourus par l’indexeur.
func init() {
	tierTouchSources = append(tierTouchSources, touchSource{table: "pse_local_files", column: "title_key", tierA: true}, touchSource{table: "pse_lang_exempt", column: "title_key", tierA: true})
	tierUntouchedTables = append(tierUntouchedTables,
		// Métadonnées audio : identifiants locaux/plugin, aucune clé de film ou série.
		"pse_audiobook_metadata_cache", "pse_audiobook_metadata_matches",
		"pse_music_access", "pse_music_credentials", "pse_ib_accounts", "pse_media_sources", "pse_media_shares", "pse_ibroadcast", "pse_ibroadcast_tracks", "pse_local_roots", "pse_music_owned",
		// réglages par bibliothèque, sans clé de titre
		"pse_library_options",
		"pse_index_activity", "pse_index_budget", "pse_index_cursor", "pse_index_source_history", "pse_index_titles",
		"pse_music_accounts", "pse_music_addon_registry", "pse_music_items", "pse_music_matches", "pse_music_playlists", "pse_music_plays", "pse_music_scrobble", "pse_music_spotify",
		"pse_playable", "pse_quebec_hidden", "pse_source_titles", "pse_pre", "pse_releases", "pse_scrob_links", "pse_nuvio_links", "pse_settings", "pse_sfr_checked", "pse_state", "pse_theme_langfree", "pse_theme_libraries", "pse_layouts_templates", "pse_layouts_history", "pse_theme_priority", "pse_theme_nosearch", "pse_tmdb_totals",
		"pse_peer_items",
		"pse_xdcc_tasks", // tâches XDCC : paquets Grabscher, sans clé de titre
		// source FTP / SFTP : fichiers du serveur et copies, sans clé de titre
		"pse_ftp_files", "pse_ftp_downloads",
		// source Alkodiques (API StreamFusion) : miroir des fichiers vérifiés, clés TMDB sans clé de titre
		"pse_alko_files", "pse_alko_checked",
		// file d'import des fiches Alkodiques : identifiants TMDB et essais, aucune intention de spectateur
		"pse_alko_import",
		// « à suivre » de Continuer à regarder : recalculé depuis l'historique, sans référence propre
		"pse_continue_next", "pse_continue_next_",
	)
}
