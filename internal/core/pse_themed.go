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
