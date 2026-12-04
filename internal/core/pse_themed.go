package core

import "context"

// Ajout Remix — voir docs/pse/FORK.fr.md. Le contenu d'une bibliothèque à
// thème Remix n'est pas limité par « uniquement les Alkodiques ».

type pseThemedKey struct{}

// WithPSEThemed marque ctx : la liste servie appartient à une bibliothèque Remix.
func WithPSEThemed(ctx context.Context) context.Context {
	return context.WithValue(ctx, pseThemedKey{}, true)
}

// PSEThemed indique si ctx a été marqué par WithPSEThemed.
func PSEThemed(ctx context.Context) bool {
	v, _ := ctx.Value(pseThemedKey{}).(bool)
	return v
}

type pseUserSearchKey struct{}

// WithPSEUserSearch marque ctx : un utilisateur cherche. Seules ces recherches
// peuvent être limitées par « uniquement les Alkodiques » ; l'administration,
// les imports et les agents restent complets.
func WithPSEUserSearch(ctx context.Context) context.Context {
	return context.WithValue(ctx, pseUserSearchKey{}, true)
}

// WithoutPSEUserSearch retire la marque.
func WithoutPSEUserSearch(ctx context.Context) context.Context {
	return context.WithValue(ctx, pseUserSearchKey{}, false)
}

// PSEUserSearch indique si ctx a été marqué par WithPSEUserSearch.
func PSEUserSearch(ctx context.Context) bool {
	v, _ := ctx.Value(pseUserSearchKey{}).(bool)
	return v
}
