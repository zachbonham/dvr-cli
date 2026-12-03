# dvr

Record a terminal session and turn it into a GIF. Works on Windows, macOS and Linux.

> **Status:** early development. Recording and rendering to GIF work on Linux, macOS, WSL and Windows. No releases yet: build from source.

## Quick start

```
dvr demo
```

That's it. `dvr demo` clears the screen and starts your shell. Run whatever you want to show, then type `exit`. `dvr` writes `demo.gif`:

- it starts when your prompt first appears, not while the shell is loading
- it leaves out the `exit` line (or Ctrl-D) you ended with
- pauses longer than 2 seconds are cut to 2 seconds
- it is cropped to the part of the screen you used, so a big window doesn't make a big, empty GIF
- it uses your terminal's colors

Give a name to use another file: `dvr demo install` writes `install.gif`. An existing GIF is never overwritten: a second `dvr demo` writes `demo-2.gif`. To record one command instead of a shell, use `dvr demo -command "make test"`.

`dvr demo` also keeps the recording (`demo.cast`), so you can make the GIF again with other settings using `dvr render`. It takes the [`rec`](#recording) and [`render`](#rendering) flags below, except `-force`, `-trim-start`, `-trim-end` and `-png`; it clears the screen unless given `-clear=false`.

The steps `dvr demo` takes are also separate commands:

```
dvr rec demo.cast              # record a shell session (asciicast v2)
dvr render demo.cast demo.gif  # render the recording to a GIF
```

## Recording

`dvr rec demo.cast` starts your shell in a new terminal and records everything it prints. Exit the shell (`exit`, or Ctrl-D on Linux and macOS) to stop.

The shell is `$SHELL` on Linux and macOS. On Windows it is the first one found of PowerShell 7 (`pwsh`), Windows PowerShell and `cmd.exe`, running in a ConPTY. The result is an [asciicast v2](https://docs.asciinema.org/manual/asciicast/v2/) file, so asciinema's player can replay it too.

| Flag | Meaning |
|---|---|
| `-command "make test"` | record one command instead of an interactive shell |
| `-title "Demo"` | title stored in the recording |
| `-countdown 3` | count down before recording starts |
| `-clear` | clear the screen before recording starts |
| `-force` | overwrite the output file if it exists |
| `-no-theme` | don't ask the terminal for its colors |

### Colors

When recording starts, `dvr` asks your terminal for its colors (foreground, background and the 16 ANSI colors) and stores them in the recording, so the GIF looks like your terminal. The "Recording to…" line says what it got:

- **with your terminal's colors**: the terminal reported every color.
- **with some of your terminal's colors**: the missing ones come from the default theme. If only the palette came back, ANSI white and black stand in for the foreground and background.
- **with your console's colors** (Windows only): the console layer in between didn't pass the color replies through, so `dvr` read the console's color table instead. Under Windows Terminal this may be the console's default scheme rather than yours.
- **the default theme will be used**: nothing came back. The default theme is Windows Terminal's Campbell.

Window resizes are recorded. Inside the recording, `DVR_RECORDING=1` is set, so your prompt can tell it is being recorded. For the same reason, `dvr rec` refuses to start inside a recording: type `exit` to finish the one you're in.

## Rendering

`dvr render demo.cast demo.gif` replays the recording through a built-in terminal emulator and draws each change to the screen. The emulator handles what shells and full-screen programs use: cursor movement, erasing, scrolling regions, 16, 256 and 24-bit colors, bold, italic, underline, strikethrough, the alternate screen, and wide characters. Box drawing, block elements and Powerline arrows are drawn as shapes, so they join up whatever the font.

| Flag | Meaning |
|---|---|
| `-font file.ttf` | draw text with this TrueType or OpenType font. Bold and italic are synthesized from it. Characters it lacks come from Go Mono |
| `-font-size 14` | font size in pixels |
| `-scale 2` | multiply all sizes, for high-density screens |
| `-max-idle 2` | shorten pauses longer than this many seconds (default 2; 0 keeps them) |
| `-trim-start 1.5` | cut this many seconds from the start |
| `-trim-end 1.5` | cut this many seconds from the end |
| `-fps 30` | at most this many frames a second (default 30, up to 50) |
| `-crop=false` | keep the terminal's full size instead of cropping to the part used |
| `-png frames` | also write each frame as a PNG image in `frames` |

Times can also be written like `500ms` or `1m30s`. The empty screen before anything appears is always left out. The last frame stays for 3 seconds before the GIF loops. Flags may go before or after the file names.

The default font is [Go Mono](https://go.dev/blog/go-fonts), built in. It has no CJK characters or emoji: those show as empty boxes unless `-font` names a font that has them. A recording that was resized is drawn at its largest size throughout.

GIFs stay small when only part of the screen changes at a time, as when typing: each frame stores just the part that changed, and frames that change nothing are dropped. Output that scrolls the whole screen is the costly case; a lower `-fps` helps.

## Build from source

Requires Go (see `go.mod` for the version).

```
go build ./cmd/dvr
```

## Roadmap

1. Scaffold: CLI skeleton and CI
2. Recorder for Linux and macOS (PTY → asciicast v2)
3. Recorder for Windows (ConPTY)
4. Theme capture from the host terminal
5. Renderer: terminal emulator → frames
6. GIF encoder and editing (`--max-idle`, trimming, fps cap)
7. Releases via GoReleaser and a Scoop bucket

## License

[MIT](LICENSE)

The built-in Go Mono font is by Bigelow & Holmes for the Go project, under [Go's BSD-style license](https://go.googlesource.com/image/+/refs/heads/master/LICENSE).
