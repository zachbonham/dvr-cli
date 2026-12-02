# dvr

Record a terminal session and turn it into a GIF. Works on Windows, macOS and Linux.

> **Status:** early development. `dvr rec` works on Linux, macOS, WSL and Windows. `dvr render` is not built yet.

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

Window resizes are recorded. Inside the recording, `DVR_RECORDING=1` is set, so your prompt can tell it is being recorded. For the same reason, `dvr rec` refuses to start inside a recording: type `exit` to finish the one you're in.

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
