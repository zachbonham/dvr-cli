# dvr

Record a terminal session and turn it into a GIF. Works on Windows, macOS and Linux.

> **Status:** early development. Recording and rendering to GIF work on Linux, macOS, WSL and Windows. No releases yet: build from source.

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
| `-png frames` | also write each frame as a PNG image in `frames` |

Times can also be written like `500ms` or `1m30s`. The last frame stays for 3 seconds before the GIF loops.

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
