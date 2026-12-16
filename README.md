# Inkdot

<img src="assets/icon.png" width="96" alt="Inkdot icon">

Fast, minimal notes + todos desktop app. Go + [Wails v2](https://wails.io), plain HTML/CSS/JS (no npm).

- Notes with pasted images (Ctrl+V), auto-save
- Todos
- GitHub-style heatmap (notes created/edited + todos completed per day), streaks, completion rate
- Light/dark follows the system

Data: `~/.config/inkdot/data.json` + `~/.config/inkdot/img/`.

Shortcuts: `Ctrl+N` new note, `Ctrl+1/2/3` Notes/Todos/Stats.

## Build

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.3
wails build -tags webkit2_41   # drop the tag if your distro only ships webkit2gtk-4.0
./build/bin/inkdot
```

Dev mode with live reload: `wails dev -tags webkit2_41`. Tests: `go test -tags webkit2_41 ./...`.

Logo made with [logo-design-skill](https://github.com/kaankiziltug/logo-design-skill); sources in `assets/logo/`.

## License

MIT
