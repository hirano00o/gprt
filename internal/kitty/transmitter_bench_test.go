package kitty

import (
	"image"
	"math/rand/v2"
	"testing"

	"github.com/hirano00o/gprt/internal/inlineimg"
)

// photoLike is a 1200x800 image with a gradient plus noise, so PNG
// compression has realistic work to do (a blank image would be unrealistically
// cheap).
func photoLike() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 1200, 800))
	rng := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < len(img.Pix); i += 4 {
		x, y := (i/4)%1200, (i/4)/1200
		img.Pix[i] = uint8(x/5) + uint8(rng.IntN(24))
		img.Pix[i+1] = uint8(y/4) + uint8(rng.IntN(24))
		img.Pix[i+2] = uint8((x+y)/8) + uint8(rng.IntN(24))
		img.Pix[i+3] = 255
	}
	return img
}

// BenchmarkPlaceNewWidth measures what one width change costs per visible
// image: rescale, PNG encode, base64 and chunking, for a placement that
// follows a 100-column pane. Each iteration uses a fresh Transmitter so the
// key is never already known.
func BenchmarkPlaceNewWidth(b *testing.B) {
	img := inlineimg.Image{Pixels: photoLike(), NaturalWidth: 2400}
	for b.Loop() {
		tx := NewTransmitter(false)
		tx.SetCellSize(8, 16)
		tx.Place("https://example.com/a.png", img, 100, 0)
		if len(tx.pending) == 0 {
			b.Fatal("nothing queued")
		}
	}
}
