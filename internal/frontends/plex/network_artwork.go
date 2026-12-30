package plex

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"net/http"

	"golang.org/x/image/draw"

	kitimages "github.com/braedonsaunders/ether/internal/frontend/kit/images"
)

type opacityReporter interface{ Opaque() bool }

// Fit the whole wordmark inside the card before Plex applies a cover crop.
// Only the current artwork selection determines whether to add a background.
func (s *Server) transformCollectionPhoto(r *http.Request, data []byte, ct string, wordmark bool) ([]byte, string, error) {
	if !wordmark || ct == "image/jpeg" {
		return s.transformPhoto(r, data, ct)
	}
	w, h := photoDimensions(r)
	w, h, err := kitimages.CanvasSize(w, h, 600, 900, true)
	if err != nil {
		return nil, "", err
	}
	render := func(context.Context) ([]byte, string, error) {
		src, err := kitimages.DecodeRaster(data)
		if err != nil {
			return data, ct, nil
		}
		if opaque, ok := src.(opacityReporter); ok && opaque.Opaque() {
			return data, ct, nil
		}
		bounds := src.Bounds()
		scale := 0.84 * min(float64(w)/float64(bounds.Dx()), float64(h)/float64(bounds.Dy()))
		lw, lh := max(1, int(float64(bounds.Dx())*scale)), max(1, int(float64(bounds.Dy())*scale))
		logo := image.NewRGBA(image.Rect(0, 0, lw, lh))
		draw.ApproxBiLinear.Scale(logo, logo.Bounds(), src, bounds, draw.Src, nil)
		canvas := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(canvas, canvas.Bounds(), image.NewUniform(wordmarkBackground(logo)), image.Point{}, draw.Src)
		at := image.Pt((w-lw)/2, (h-lh)/2)
		draw.Draw(canvas, logo.Bounds().Add(at), logo, image.Point{}, draw.Over)
		return kitimages.EncodeRaster(canvas, "png", 0)
	}
	var out []byte
	var outType string
	if cache, ok := s.svc().images.(kitimages.VariantCache); ok {
		out, outType, err = cache.Variant(r.Context(), data, ct, fmt.Sprintf("plex-wordmark-v1/%dx%d", w, h), render)
	} else {
		out, outType, err = render(r.Context())
	}
	if err != nil {
		return nil, "", err
	}
	return s.transformPhoto(r, out, outType)
}

// RGBA stores premultiplied channels. Weight by alpha so transparent
// margins have no influence on the choice between a light and dark card.
func wordmarkBackground(logo *image.RGBA) color.Gray {
	var luma, alpha uint64
	for p := logo.Pix; len(p) >= 4; p = p[4:] {
		luma += 299*uint64(p[0]) + 587*uint64(p[1]) + 114*uint64(p[2])
		alpha += uint64(p[3])
	}
	if luma < 500*alpha {
		return color.Gray{Y: 244}
	}
	return color.Gray{Y: 28}
}
