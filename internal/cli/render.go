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

// renderFlags are the flags render and demo share: how the GIF looks and
// its timing.
type renderFlags struct {
	font     *string
	fontSize *float64
	scale    *int
	maxIdle  *seconds
	fps      *int
	crop     *bool
}

func addRenderFlags(set *flag.FlagSet) renderFlags {
	f := renderFlags{
		font:     set.String("font", "", "draw text in the installed font `name`, or the font file at that path (default: the terminal's font)"),
		fontSize: set.Float64("font-size", render.DefaultFontSize, "font size in `pixels`"),
		scale:    set.Int("scale", 1, "multiply all sizes by `n`, for high-density screens"),
		maxIdle:  new(seconds(anim.DefaultMaxIdle)),
		fps:      set.Int("fps", anim.DefaultFPS, "at most `n` frames a second (1 to 50)"),
		crop:     set.Bool("crop", true, "make the GIF only as big as the part of the screen used (-crop=false keeps the whole terminal)"),
	}
	set.Var(f.maxIdle, "max-idle", "shorten pauses longer than `seconds` to that (0 keeps them)")
	return f
}

func (f renderFlags) check() error {
	if *f.fontSize <= 0 {
		return errors.New("-font-size must be positive")
	}
	if *f.scale < 1 {
		return errors.New("-scale must be at least 1")
	}
	if *f.fps < 1 || *f.fps > anim.MaxFPS {
		return fmt.Errorf("-fps must be between 1 and %d", anim.MaxFPS)
	}
	return nil
}

// edit is the timing the flags give. The empty screen before a recording
// shows anything is always left out.
func (f renderFlags) edit() anim.Edit {
	return anim.Edit{MaxIdle: time.Duration(*f.maxIdle), FPS: *f.fps, Crop: *f.crop, SkipBlankStart: true}
}

// renderer makes the renderer the flags and the recording ask for. It
// also says which font it draws with.
func (f renderFlags) renderer(h cast.Header) (*render.Renderer, string, error) {
	font, note, err := chooseFont(*f.font, h)
	if err != nil {
		return nil, "", err
	}
	r, err := render.New(render.Options{
		Theme:     theme.FromCast(h.Theme),
		Font:      font,
		Fallbacks: fallbacks(),
		FontSize:  *f.fontSize,
		Scale:     *f.scale,
	})
	return r, note, err
}

func setupRender(set *flag.FlagSet) runFunc {
	flags := addRenderFlags(set)
	var trimStart, trimEnd seconds
	set.Var(&trimStart, "trim-start", "cut `seconds` from the start")
	set.Var(&trimEnd, "trim-end", "cut `seconds` from the end")
	pngDir := set.String("png", "", "also write each frame as a PNG image in `dir`")

	return func(s Streams, args []string) error {
		if err := flags.check(); err != nil {
			return err
		}
		edit := flags.edit()
		edit.TrimStart, edit.TrimEnd = time.Duration(trimStart), time.Duration(trimEnd)

		h, events, err := readCast(args[0])
		if err != nil {
			return err
		}
		r, font, err := flags.renderer(h)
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
		fmt.Fprintf(s.Stderr, "Wrote %s: %s, in %s\n", args[1], describe(stats, size), font)
		return nil
	}
}

func readCast(path string) (cast.Header, []cast.Event, error) {
	in, err := os.Open(path)
	if err != nil {
		return cast.Header{}, nil, err
	}
	defer in.Close()
	h, events, err := cast.Decode(in)
	if err != nil {
		return cast.Header{}, nil, fmt.Errorf("%s: %w", path, err)
	}
	return h, events, nil
}

// describe says how long and how big a GIF is.
func describe(stats anim.Stats, size int64) string {
	return fmt.Sprintf("%d frames, %.1fs, %s", stats.Frames, stats.Duration.Seconds(), kilobytes(size))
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
