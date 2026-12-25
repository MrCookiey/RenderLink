package main

import (
	"image"
	"image/color"
	"testing"
)

func TestShotColours(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	pixel := color.NRGBA{210, 54, 93, 123}
	src.SetNRGBA(0, 0, pixel)
	for _, l := range colourLooks {
		if l.apply(src, 0).NRGBAAt(0, 0) != pixel {
			t.Fatal(l.Name)
		}
		got := l.apply(src, 1).NRGBAAt(0, 0)
		if got == pixel || got.A != pixel.A {
			t.Fatal(l.Name, got)
		}
		if l.Name == "Noir" && (got.R != got.G || got.G != got.B) {
			t.Fatal(got)
		}
	}
	if findLook("unknown") != nil || src.NRGBAAt(0, 0) != pixel {
		t.Fatal("unexpected look or modified original")
	}
}
