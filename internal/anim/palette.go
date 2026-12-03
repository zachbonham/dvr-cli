package anim

import (
	"cmp"
	"image"
	"image/color"
	"slices"
)

// histogram counts the colors of an animation's pixels.
type histogram map[color.RGBA]int

// add counts the pixels of img inside r. Runs of one color, which most
// of a terminal is, are counted at once.
func (h histogram) add(img *image.RGBA, r image.Rectangle) {
	var run color.RGBA
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		i := img.PixOffset(r.Min.X, y)
		for x := r.Min.X; x < r.Max.X; x++ {
			p := img.Pix[i : i+4 : i+4]
			c := color.RGBA{p[0], p[1], p[2], 0xff}
			if c != run {
				if n > 0 {
					h[run] += n
				}
				run, n = c, 0
			}
			n++
			i += 4
		}
	}
	if n > 0 {
		h[run] += n
	}
}

// exactColors are always in the palette as they are, when there are more
// colors than fit: the most common ones, which are the theme's background,
// text and the like. The rest share the remaining slots.
const exactColors = 32

// palette picks n colors for h. If h has n colors or fewer, they are used
// as they are. Otherwise the most common colors are kept, and the rest
// are grouped by median cut, each group becoming its weighted average.
func (h histogram) palette(n int) []color.RGBA {
	type entry struct {
		c     color.RGBA
		count int
	}
	all := make([]entry, 0, len(h))
	for c, count := range h {
		all = append(all, entry{c, count})
	}
	// Most common first; ties by color, so the result does not depend on
	// map order.
	slices.SortFunc(all, func(a, b entry) int {
		if a.count != b.count {
			return cmp.Compare(b.count, a.count)
		}
		return cmp.Compare(pack(a.c), pack(b.c))
	})
	if len(all) <= n {
		out := make([]color.RGBA, len(all))
		for i, e := range all {
			out[i] = e.c
		}
		return out
	}

	keep := min(exactColors, n/2)
	out := make([]color.RGBA, 0, n)
	for _, e := range all[:keep] {
		out = append(out, e.c)
	}
	rest := make([]weighted, len(all)-keep)
	for i, e := range all[keep:] {
		rest[i] = weighted{e.c, e.count}
	}
	return append(out, medianCut(rest, n-keep)...)
}

type weighted struct {
	c     color.RGBA
	count int
}

// medianCut splits colors into n boxes, each time splitting the box with
// the widest channel range at its weighted median, and returns each box's
// weighted average.
func medianCut(colors []weighted, n int) []color.RGBA {
	boxes := [][]weighted{colors}
	for len(boxes) < n {
		// The box to split: the widest range of any channel.
		best, bestRange, bestCh := -1, 0, 0
		for i, b := range boxes {
			if len(b) < 2 {
				continue
			}
			for ch := range 3 {
				lo, hi := 255, 0
				for _, w := range b {
					v := channel(w.c, ch)
					lo, hi = min(lo, v), max(hi, v)
				}
				if hi-lo > bestRange || best < 0 {
					best, bestRange, bestCh = i, hi-lo, ch
				}
			}
		}
		if best < 0 {
			break // every box is one color
		}
		b := boxes[best]
		slices.SortFunc(b, func(x, y weighted) int {
			if d := cmp.Compare(channel(x.c, bestCh), channel(y.c, bestCh)); d != 0 {
				return d
			}
			return cmp.Compare(pack(x.c), pack(y.c))
		})
		total := 0
		for _, w := range b {
			total += w.count
		}
		// Split where half the weight is on each side, leaving at least
		// one color in each half.
		cut, sum := 1, 0
		for i, w := range b[:len(b)-1] {
			sum += w.count
			cut = i + 1
			if 2*sum >= total {
				break
			}
		}
		boxes[best] = b[:cut]
		boxes = append(boxes, b[cut:])
	}

	out := make([]color.RGBA, len(boxes))
	for i, b := range boxes {
		var r, g, bl, total int
		for _, w := range b {
			r += int(w.c.R) * w.count
			g += int(w.c.G) * w.count
			bl += int(w.c.B) * w.count
			total += w.count
		}
		total = max(total, 1)
		out[i] = color.RGBA{uint8((r + total/2) / total), uint8((g + total/2) / total), uint8((bl + total/2) / total), 0xff}
	}
	return out
}

func channel(c color.RGBA, ch int) int {
	switch ch {
	case 0:
		return int(c.R)
	case 1:
		return int(c.G)
	}
	return int(c.B)
}

func pack(c color.RGBA) uint32 { return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B) }

// mapper finds the nearest palette color, remembering its answers.
type mapper struct {
	pal   []color.RGBA
	cache map[color.RGBA]uint8
}

func newMapper(pal []color.RGBA) *mapper {
	m := &mapper{pal: pal, cache: make(map[color.RGBA]uint8, len(pal))}
	for i, c := range pal {
		if _, ok := m.cache[c]; !ok {
			m.cache[c] = uint8(i)
		}
	}
	return m
}

func (m *mapper) index(c color.RGBA) uint8 {
	if i, ok := m.cache[c]; ok {
		return i
	}
	best, bestD := 0, -1
	for i, p := range m.pal {
		// Squared distance, weighted roughly by how sensitive the eye is
		// to each channel.
		dr, dg, db := int(c.R)-int(p.R), int(c.G)-int(p.G), int(c.B)-int(p.B)
		d := 2*dr*dr + 4*dg*dg + 3*db*db
		if bestD < 0 || d < bestD {
			best, bestD = i, d
		}
	}
	m.cache[c] = uint8(best)
	return uint8(best)
}
