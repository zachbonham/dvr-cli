# dvr

Record a terminal session and turn it into a GIF. Works on Windows, macOS and Linux.

> **Status:** early development. The commands exist but don't do anything yet.

```
dvr rec demo.cast              # record a shell session (asciicast v2)
dvr render demo.cast demo.gif  # render the recording to a GIF
```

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
