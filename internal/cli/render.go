package cli

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/zachbonham/dvr-cli/internal/cast"
	"github.com/zachbonham/dvr-cli/internal/render"
	"github.com/zachbonham/dvr-cli/internal/theme"
	"github.com/zachbonham/dvr-cli/internal/vt"
)

// errNoGIF is returned until the GIF encoder is built.
var errNoGIF = errors.New("writing GIFs is not built yet; use -png DIR to write the frames as PNG images")

func setupRender(set *flag.FlagSet) runFunc {
	fontFile := set.String("font", "", "draw text with the TrueType or OpenType font in `file` (default: the built-in Go Mono)")
	fontSize := set.Float64("font-size", render.DefaultFontSize, "font size in `pixels`")
	scale := set.Int("scale", 1, "multiply all sizes by `n`, for high-density screens")
	pngDir := set.String("png", "", "write each frame as a PNG image in `dir` instead of the GIF")

	return func(s Streams, args []string) error {
		if *fontSize <= 0 {
			return errors.New("-font-size must be positive")
		}
		if *scale < 1 {
			return errors.New("-scale must be at least 1")
		}
		if *pngDir == "" {
			return errNoGIF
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

		if err := os.MkdirAll(*pngDir, 0o755); err != nil {
			return err
		}
		img := image.NewRGBA(image.Rectangle{Max: r.Size(render.MaxSize(h, events))})
		n := 0
		err = render.Play(h, events, func(at time.Duration, t *vt.Terminal) error {
			n++
			r.Draw(img, t)
			name := fmt.Sprintf("frame-%05d-%dms.png", n, at.Milliseconds())
			return writePNG(filepath.Join(*pngDir, name), img)
		})
		if err != nil {
			return err
		}
		fmt.Fprintf(s.Stderr, "Wrote %d frames to %s\n", n, *pngDir)
		return nil
	}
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
