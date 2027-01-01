package frontend

// PSEThemeCatalog est une rangée de bibliothèque Remix publiée comme
// catalogue par un client qui n'a pas de notion de bibliothèque (Stremio).
// ID est l'identifiant de la collection ; Type vaut « movie » ou « series ».
type PSEThemeCatalog struct {
	ID   string
	Name string
	Type string
	// Library et Row séparent Name ; Row est vide pour la bibliothèque entière.
	// Key est la collection de la rangée (0 si inconnue).
	Library string
	Row     string
	Key     RatingKey
}
