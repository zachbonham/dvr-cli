package cli

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/zachbonham/dvr-cli/internal/anim"
	"github.com/zachbonham/dvr-cli/internal/cast"
	"github.com/zachbonham/dvr-cli/internal/render"
	"github.com/zachbonham/dvr-cli/internal/theme"
)

func setupRender(set *flag.FlagSet) runFunc {
	fontFile := set.String("font", "", "draw text with the TrueType or OpenType font in `file` (default: the built-in Go Mono)")
	fontSize := set.Float64("font-size", render.DefaultFontSize, "font size in `pixels`")
	scale := set.Int("scale", 1, "multiply all sizes by `n`, for high-density screens")
	maxIdle := seconds(anim.DefaultMaxIdle)
	set.Var(&maxIdle, "max-idle", "shorten pauses longer than `seconds` to that (0 keeps them)")
	var trimStart, trimEnd seconds
	set.Var(&trimStart, "trim-start", "cut `seconds` from the start")
	set.Var(&trimEnd, "trim-end", "cut `seconds` from the end")
	fps := set.Int("fps", anim.DefaultFPS, "at most `n` frames a second (1 to 50)")
	pngDir := set.String("png", "", "also write each frame as a PNG image in `dir`")

	return func(s Streams, args []string) error {
		if *fontSize <= 0 {
			return errors.New("-font-size must be positive")
		}
		if *scale < 1 {
			return errors.New("-scale must be at least 1")
		}
		if *fps < 1 || *fps > anim.MaxFPS {
			return fmt.Errorf("-fps must be between 1 and %d", anim.MaxFPS)
		}
		edit := anim.Edit{
			TrimStart: time.Duration(trimStart),
			TrimEnd:   time.Duration(trimEnd),
			MaxIdle:   time.Duration(maxIdle),
			FPS:       *fps,
		}

		in, err := os.Open(args[0])
		if err != nil {
			return err
		}
		h, events, err := cast.Decode(in)
		in.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", args[0], err)
		}

		opts := render.Options{Theme: theme.FromCast(h.Theme), FontSize: *fontSize, Scale: *scale}
		if *fontFile != "" {
			if opts.Font, err = os.ReadFile(*fontFile); err != nil {
				return err
			}
		}
		r, err := render.New(opts)
		if err != nil {
			return err
		}

		if *pngDir != "" {
			if err := writeFrames(*pngDir, h, events, r, edit); err != nil {
				return err
			}
		}
		stats, size, err := writeGIF(args[1], h, events, r, edit)
		if err != nil {
			return err
		}
		fmt.Fprintf(s.Stderr, "Wrote %s: %d frames, %.1fs, %s\n", args[1], stats.Frames, stats.Duration.Seconds(), kilobytes(size))
		return nil
	}
}

// writeGIF writes the GIF to a temporary file beside path and renames it
// into place, so a failure leaves no half-written GIF.
func writeGIF(path string, h cast.Header, events []cast.Event, r *render.Renderer, e anim.Edit) (anim.Stats, int64, error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".dvr-*.gif")
	if err != nil {
		return anim.Stats{}, 0, err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // after a successful rename, there is nothing to remove

	w := bufio.NewWriter(f)
	stats, err := anim.GIF(w, h, events, r, e)
	if err == nil {
		err = w.Flush()
	}
	var size int64
	if err == nil {
		size, err = f.Seek(0, io.SeekCurrent)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return anim.Stats{}, 0, err
	}
	// CreateTemp makes the file readable by its owner only.
	if err := os.Chmod(tmp, 0o644); err != nil {
		return anim.Stats{}, 0, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return anim.Stats{}, 0, err
	}
	return stats, size, nil
}

// writeFrames writes the animation's frames as PNGs, named by number and
// start time.
func writeFrames(dir string, h cast.Header, events []cast.Event, r *render.Renderer, e anim.Edit) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	n := 0
	_, err := anim.Frames(h, events, r, e, func(img *image.RGBA, start time.Duration) error {
		n++
		return writePNG(filepath.Join(dir, fmt.Sprintf("frame-%05d-%dms.png", n, start.Milliseconds())), img)
	})
	return err
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func kilobytes(n int64) string {
	if n < 1024*1024 {
		return fmt.Sprintf("%d KB", (n+1023)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

// seconds is a flag holding a time, given as seconds ("2", "0.5") or as
// a Go duration ("1.5s", "500ms").
type seconds time.Duration

func (s *seconds) String() string {
	return strconv.FormatFloat(time.Duration(*s).Seconds(), 'f', -1, 64)
}

func (s *seconds) Set(v string) error {
	if f, err := strconv.ParseFloat(v, 64); err == nil {
		if f < 0 {
			return errors.New("must not be negative")
		}
		*s = seconds(time.Duration(f * float64(time.Second)))
		return nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return errors.New("must be seconds, like 2 or 0.5")
	}
	if d < 0 {
		return errors.New("must not be negative")
	}
	*s = seconds(d)
	return nil
}
