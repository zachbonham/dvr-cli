package render

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/gomono"

	"github.com/zachbonham/dvr-cli/internal/cast"
	"github.com/zachbonham/dvr-cli/internal/theme"
	"github.com/zachbonham/dvr-cli/internal/vt"
)

var update = flag.Bool("update", false, "rewrite the golden images in testdata")

// styles shows colors and attributes.
const styles = "" +
	"\x1b[30m0\x1b[31m1\x1b[32m2\x1b[33m3\x1b[34m4\x1b[35m5\x1b[36m6\x1b[37m7" +
	"\x1b[90m8\x1b[91m9\x1b[92mA\x1b[93mB\x1b[94mC\x1b[95mD\x1b[96mE\x1b[97mF\x1b[m\r\n" +
	"\x1b[40m \x1b[41m \x1b[42m \x1b[43m \x1b[44m \x1b[45m \x1b[46m \x1b[47m " +
	"\x1b[100m \x1b[101m \x1b[102m \x1b[103m \x1b[104m \x1b[105m \x1b[106m \x1b[107m \x1b[m\r\n" +
	"\x1b[1mbold\x1b[m \x1b[3mitalic\x1b[m \x1b[1;3mboth\x1b[m \x1b[2mfaint\x1b[m\r\n" +
	"\x1b[4munder\x1b[m \x1b[9mstrike\x1b[m \x1b[53mover\x1b[m \x1b[7minverse\x1b[m \x1b[8mhidden\x1b[m\r\n" +
	"\x1b[38;5;208m256\x1b[m \x1b[48;5;24m bg \x1b[m \x1b[38;2;255;105;180mtrue\x1b[48;2;40;40;90mcolor\x1b[m\r\n" +
	"$ cursor"

// shapes shows the drawn characters, wide characters and accents.
const shapes = "" +
	"┌──┬──┐ ╔══╦══╗ ┏━━┳━━┓\r\n" +
	"│ab│cd│ ║ab║cd║ ┃ab┃cd┃\r\n" +
	"├──┼──┤ ╠══╬══╣ ┣━━╋━━┫\r\n" +
	"╰──┴──╯ ╚══╩══╝ ┗━━┻━━┛\r\n" +
	"▀▄█▌▐░▒▓▖▗▘▝▚▞▙▟ ▁▂▃▄▅▆▇█\r\n" +
	"\x1b[44m dir \x1b[34;42m\x1b[30m git \x1b[32;49m\x1b[m   \r\n" +
	"wide:世界 accent:é missing:\U0001F600!\x1b[5 q"

// testTheme is a theme unlike the default, so a test catches it being
// ignored.
var testTheme = theme.Theme{
	FG: color.RGBA{0xe0, 0xde, 0xf4, 0xff},
	BG: color.RGBA{0x19, 0x17, 0x24, 0xff},
	Palette: [16]color.RGBA{
		{0x26, 0x23, 0x3a, 0xff}, {0xeb, 0x6f, 0x92, 0xff}, {0x31, 0x74, 0x8f, 0xff}, {0xf6, 0xc1, 0x77, 0xff},
		{0x9c, 0xcf, 0xd8, 0xff}, {0xc4, 0xa7, 0xe7, 0xff}, {0xeb, 0xbc, 0xba, 0xff}, {0xe0, 0xde, 0xf4, 0xff},
		{0x6e, 0x6a, 0x86, 0xff}, {0xeb, 0x6f, 0x92, 0xff}, {0x31, 0x74, 0x8f, 0xff}, {0xf6, 0xc1, 0x77, 0xff},
		{0x9c, 0xcf, 0xd8, 0xff}, {0xc4, 0xa7, 0xe7, 0xff}, {0xeb, 0xbc, 0xba, 0xff}, {0xff, 0xff, 0xff, 0xff},
	},
}

func TestGolden(t *testing.T) {
	tests := []struct {
		name       string
		cols, rows int
		input      string
		opts       Options
	}{
		{"styles", 40, 6, styles, Options{Theme: testTheme}},
		{"default-theme", 40, 6, styles, Options{Theme: theme.Default}},
		{"shapes", 32, 7, shapes, Options{Theme: testTheme}},
		{"scale2", 16, 2, "\x1b[1mdvr\x1b[m \x1b[3mrec\x1b[m ┼█\r\n$ \x1b[3 q", Options{Theme: testTheme, Scale: 2}},
		{"synthetic", 24, 2, "regular \x1b[1mbold\x1b[m \x1b[3mitalic\x1b[m\r\n\x1b[?25l", Options{Theme: testTheme, Font: Family{{Data: gomono.TTF}}}},
		{"big-font", 12, 2, "Big 14→20\r\n\x1b[?25l", Options{Theme: testTheme, FontSize: 20, LineHeight: 1.5, Padding: 4}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := New(tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			term := vt.New(tt.cols, tt.rows)
			term.Write([]byte(tt.input))
			compareGolden(t, tt.name, r.Image(term))
		})
	}
}

// compareGolden compares img with testdata/name.png. Glyph edges may
// differ by a little between CPUs (arm64 fuses multiply-adds), so each
// channel may be off by a small amount.
func compareGolden(t *testing.T, name string, img *image.RGBA) {
	t.Helper()
	path := filepath.Join("testdata", name+".png")
	if *update {
		if err := writePNG(path, img); err != nil {
			t.Fatal(err)
		}
		return
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/render -update to create it)", err)
	}
	defer f.Close()
	want, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if want.Bounds() != img.Bounds() {
		t.Fatalf("size = %v, want %v", img.Bounds(), want.Bounds())
	}
	const tolerance = 12
	bad := 0
	var first image.Point
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			g := img.RGBAAt(x, y)
			wr, wg, wb, _ := want.At(x, y).RGBA()
			if diff(g.R, wr) > tolerance || diff(g.G, wg) > tolerance || diff(g.B, wb) > tolerance {
				if bad == 0 {
					first = image.Pt(x, y)
				}
				bad++
			}
		}
	}
	if bad > 0 {
		out := filepath.Join(t.TempDir(), name+".png")
		if err := writePNG(out, img); err != nil {
			t.Log(err)
		}
		t.Errorf("%d pixels differ from %s, the first at %v; got image: %s", bad, path, first, out)
	}
}

func diff(a uint8, b uint32) int {
	d := int(a) - int(b>>8)
	if d < 0 {
		return -d
	}
	return d
}

func writePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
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

func TestSize(t *testing.T) {
	r, err := New(Options{Theme: theme.Default, Scale: 2, Padding: 5})
	if err != nil {
		t.Fatal(err)
	}
	w, h := r.CellSize()
	if w <= 0 || h != 34 { // 14 * 2 * 1.2, rounded
		t.Errorf("cell size = %dx%d", w, h)
	}
	if got, want := r.Size(80, 24), image.Pt(80*w+20, 24*h+20); got != want {
		t.Errorf("Size = %v, want %v", got, want)
	}
}

func TestNewErrors(t *testing.T) {
	if _, err := New(Options{Font: Family{{Data: []byte("not a font")}}}); err == nil {
		t.Error("New accepted a bad font")
	}
	if _, err := New(Options{Scale: -1}); err == nil {
		t.Error("New accepted a negative scale")
	}
}

func TestColors(t *testing.T) {
	r, _ := New(Options{Theme: testTheme})
	tests := []struct {
		c    vt.Color
		want color.RGBA
	}{
		{vt.Color{}, testTheme.FG},
		{vt.Indexed(1), testTheme.Palette[1]},
		{vt.Indexed(15), testTheme.Palette[15]},
		{vt.Indexed(16), color.RGBA{0, 0, 0, 0xff}},
		{vt.Indexed(196), color.RGBA{0xff, 0, 0, 0xff}},
		{vt.Indexed(110), color.RGBA{135, 175, 215, 0xff}},
		{vt.Indexed(232), color.RGBA{8, 8, 8, 0xff}},
		{vt.Indexed(255), color.RGBA{238, 238, 238, 0xff}},
		{vt.RGB(1, 2, 3), color.RGBA{1, 2, 3, 0xff}},
	}
	for _, tt := range tests {
		if got := r.color(tt.c, testTheme.FG); got != tt.want {
			t.Errorf("color(%+v) = %v, want %v", tt.c, got, tt.want)
		}
	}
	fg, bg := r.colors(vt.Style{Attrs: vt.Inverse})
	if fg != testTheme.BG || bg != testTheme.FG {
		t.Errorf("inverse = %v on %v", fg, bg)
	}
}

func TestPlay(t *testing.T) {
	h := cast.Header{Width: 10, Height: 2}
	ms := time.Millisecond
	events := []cast.Event{
		{Time: 10 * ms, Code: cast.Output, Data: "a"},
		{Time: 10 * ms, Code: cast.Output, Data: "b"}, // same time: one frame
		{Time: 20 * ms, Code: cast.Input, Data: "x"},  // input changes nothing
		{Time: 30 * ms, Code: cast.Output, Data: "\x07"},
		{Time: 40 * ms, Code: cast.Resize, Data: "20x3"},
		{Time: 50 * ms, Code: cast.Marker, Data: "chapter"},
		{Time: 60 * ms, Code: cast.Output, Data: "\r\nc"},
	}
	var got []string
	err := Play(h, events, func(at time.Duration, term *vt.Terminal) error {
		cols, rows := term.Size()
		got = append(got, fmt.Sprintf("%v %dx%d %q", at, cols, rows, term.String()))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`0s 10x2 "\n"`,
		`10ms 10x2 "ab\n"`,
		`40ms 20x3 "ab\n\n"`,
		`60ms 20x3 "ab\nc\n"`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("frames:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	if c, r := MaxSize(h, events); c != 20 || r != 3 {
		t.Errorf("MaxSize = %dx%d, want 20x3", c, r)
	}
}
