package anim

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"io"
	"time"

	"github.com/zachbonham/dvr-cli/internal/cast"
	"github.com/zachbonham/dvr-cli/internal/render"
)

// transparent is the palette index for pixels that are the same as in the
// frame before. Each frame after the first stores only the rectangle that
// changed, with its unchanged pixels transparent: they compress well, and
// the earlier frame shows through.
const transparent = 255

// Stats describe an encoded animation.
type Stats struct {
	Frames   int
	Duration time.Duration
}

// GIF replays a recording, draws it with r, edits its timing with e and
// writes it to w as a looping GIF. The recording is drawn twice: once to
// choose the colors, once to encode.
func GIF(w io.Writer, h cast.Header, events []cast.Event, r *render.Renderer, e Edit) (Stats, error) {
	// Pass 1: count colors, in the parts of each frame that change.
	hist := histogram{}
	var prev *image.RGBA
	_, err := Frames(h, events, r, e, func(img *image.RGBA, _ time.Duration) error {
		if prev == nil {
			prev = image.NewRGBA(img.Bounds())
			hist.add(img, img.Bounds())
		} else {
			hist.add(img, changed(prev, img))
		}
		copy(prev.Pix, img.Pix)
		return nil
	})
	if err != nil {
		return Stats{}, err
	}
	pal := hist.palette(transparent)
	m := newMapper(pal)
	// The GIF encoder takes the first color with zero alpha as the
	// transparent one, so unused slots are opaque.
	gp := make(color.Palette, 256)
	for i := range gp {
		gp[i] = color.RGBA{A: 0xff}
	}
	for i, c := range pal {
		gp[i] = c
	}
	gp[transparent] = color.RGBA{}

	// Pass 2: encode.
	anim := &gif.GIF{LoopCount: 0}
	var starts []time.Duration
	prev = nil
	end, err := Frames(h, events, r, e, func(img *image.RGBA, start time.Duration) error {
		var frame *image.Paletted
		if prev == nil {
			prev = image.NewRGBA(img.Bounds())
			frame = paletted(img, img.Bounds(), nil, gp, m)
			anim.Config = image.Config{ColorModel: gp, Width: img.Bounds().Dx(), Height: img.Bounds().Dy()}
		} else {
			rect := changed(prev, img)
			if rect.Empty() {
				return nil // same once quantized
			}
			frame = paletted(img, rect, prev, gp, m)
		}
		copy(prev.Pix, img.Pix)
		anim.Image = append(anim.Image, frame)
		anim.Disposal = append(anim.Disposal, gif.DisposalNone)
		starts = append(starts, start)
		return nil
	})
	if err != nil {
		return Stats{}, err
	}
	if len(anim.Image) == 0 {
		return Stats{}, errors.New("the recording has nothing to show")
	}
	// Delays in hundredths of a second, rounded from the start times so
	// rounding errors do not add up.
	starts = append(starts, end)
	cs := func(d time.Duration) int { return int((d + 5*time.Millisecond) / (10 * time.Millisecond)) }
	for i := range anim.Image {
		anim.Delay = append(anim.Delay, max(cs(starts[i+1])-cs(starts[i]), 2))
	}
	if err := gif.EncodeAll(w, anim); err != nil {
		return Stats{}, err
	}
	return Stats{Frames: len(anim.Image), Duration: end}, nil
}

// changed returns the smallest rectangle holding every pixel that differs
// between a and b, which have the same bounds.
func changed(a, b *image.RGBA) image.Rectangle {
	bounds := b.Bounds()
	stride := b.Stride
	minY, maxY := -1, -1
	for y := 0; y < bounds.Dy(); y++ {
		row := y * stride
		if !bytes.Equal(a.Pix[row:row+4*bounds.Dx()], b.Pix[row:row+4*bounds.Dx()]) {
			if minY < 0 {
				minY = y
			}
			maxY = y
		}
	}
	if minY < 0 {
		return image.Rectangle{}
	}
	// Each row is scanned in from both ends, stopping at the first
	// difference or at what earlier rows already cover.
	minX, maxX := bounds.Dx(), -1
	same := func(i int) bool { return a.Pix[i] == b.Pix[i] && a.Pix[i+1] == b.Pix[i+1] && a.Pix[i+2] == b.Pix[i+2] }
	for y := minY; y <= maxY; y++ {
		row := y * stride
		for x := 0; x < minX; x++ {
			if !same(row + 4*x) {
				minX = x
				break
			}
		}
		for x := bounds.Dx() - 1; x > maxX; x-- {
			if !same(row + 4*x) {
				maxX = x
				break
			}
		}
	}
	return image.Rect(minX, minY, maxX+1, maxY+1).Add(bounds.Min)
}

// paletted converts the rect part of img to palette colors. Pixels the
// same as in prev, if given, become transparent.
func paletted(img *image.RGBA, rect image.Rectangle, prev *image.RGBA, gp color.Palette, m *mapper) *image.Paletted {
	out := image.NewPaletted(rect, gp)
	// The last color looked up, since neighbors are usually the same.
	last, lastIndex := color.RGBA{}, -1
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		i := img.PixOffset(rect.Min.X, y)
		o := out.PixOffset(rect.Min.X, y)
		for x := rect.Min.X; x < rect.Max.X; x++ {
			p := img.Pix[i : i+4 : i+4]
			if prev != nil && prev.Pix[i] == p[0] && prev.Pix[i+1] == p[1] && prev.Pix[i+2] == p[2] {
				out.Pix[o] = transparent
			} else {
				c := color.RGBA{p[0], p[1], p[2], 0xff}
				if lastIndex < 0 || c != last {
					last, lastIndex = c, int(m.index(c))
				}
				out.Pix[o] = uint8(lastIndex)
			}
			i += 4
			o++
		}
	}
	return out
}
