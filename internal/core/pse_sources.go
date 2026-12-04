package core

import "context"

// Ajout Remix — voir docs/pse/FORK.fr.md. Choix de sources de la bibliothèque
// Ether dont on assemble les rangées recommandées (voir Filter.PSESources).

type pseSourcesKey struct{}

// WithPSESources attache à ctx le choix de la bibliothèque ; vide, il efface
// celui d'un contexte parent.
func WithPSESources(ctx context.Context, sources string) context.Context {
	return context.WithValue(ctx, pseSourcesKey{}, sources)
}

// PSESources renvoie le choix attaché par WithPSESources.
func PSESources(ctx context.Context) string {
	v, _ := ctx.Value(pseSourcesKey{}).(string)
	return v
}
