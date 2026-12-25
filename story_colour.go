package main

import (
	"context"
	"image"
	"image/draw"
)

// Each row operates on sRGB channels plus a normalized offset. The dashboard
// uses these same coefficients for its SVG preview.
type colourLook struct {
	Name   string
	Matrix [15]float64
}

var colourLooks = []colourLook{
	{"Amber film", [15]float64{1.06, .09, 0, 0, .01, 0, 1, .03, 0, 0, .02, .05, .78, 0, 0}},
	{"Cool dusk", [15]float64{.78, .05, 0, 0, 0, 0, .96, .07, 0, 0, 0, .1, 1.08, 0, .02}},
	{"Rose", [15]float64{1.04, .08, 0, 0, .02, 0, .88, .03, 0, 0, .06, 0, .97, 0, .015}},
	{"Matte", [15]float64{.63, .12, .05, 0, .13, .07, .69, .04, 0, .13, .04, .11, .65, 0, .13}},
	{"Chrome", [15]float64{.58, .54, .08, 0, -.1, .18, .94, .08, 0, -.1, .18, .54, .48, 0, -.1}},
	{"Vivid", [15]float64{1.5, -.36, -.04, 0, -.05, -.11, 1.25, -.04, 0, -.05, -.11, -.36, 1.57, 0, -.05}},
	{"Noir", [15]float64{.27, .9, .09, 0, -.13, .27, .9, .09, 0, -.13, .27, .9, .09, 0, -.13}},
}

func findLook(name string) *colourLook {
	for i := range colourLooks {
		if colourLooks[i].Name == name {
			return &colourLooks[i]
		}
	}
	return nil
}
func (l colourLook) apply(src image.Image, amount float64) *image.NRGBA {
	dst := image.NewNRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	m := l.Matrix
	for i := 0; i < len(dst.Pix); i += 4 {
		px := dst.Pix[i : i+4]
		r, g, b := float64(px[0]), float64(px[1]), float64(px[2])
		for c := 0; c < 3; c++ {
			j := 5 * c
			v := m[j]*r + m[j+1]*g + m[j+2]*b + 255*m[j+4]
			px[c] = byte(min(255, max(0, amount*v+(1-amount)*float64(px[c])+.5)))
		}
	}
	return dst
}
func colourShot(ctx context.Context, b *board, p Pair, a storyRequest) error {
	old := b.Cards[a.Index]
	b.Status = "Mac · Applying " + a.Look
	b.meter.stage(b.Status)
	saveBoard(*b)
	img, err := storyPixels(ctx, p, old.File)
	if err != nil {
		return err
	}
	ref, err := uploadPixels(ctx, p, findLook(a.Look).apply(img, a.Strength))
	if err != nil {
		return err
	}
	file, err := submitStory(ctx, p, exactGraph(ref), ".png", b.meter)
	if err != nil {
		return err
	}
	b.Undo[a.Index] = old
	b.Cards[a.Index] = still{file, old.Prompt}
	b.Status = a.Look + " saved. Review the colour before approving."
	return nil
}
