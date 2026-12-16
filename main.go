package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

//go:embed all:frontend
var assets embed.FS

//go:embed assets/icon.png
var icon []byte

func main() {
	cfg, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	dir := filepath.Join(cfg, "inkdot")
	// one-time move of data from the app's old name
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		os.Rename(filepath.Join(cfg, "notepad"), dir)
	}
	store, err := OpenStore(dir)
	if err != nil {
		log.Fatal(err)
	}
	ui, _ := fs.Sub(assets, "frontend")

	err = wails.Run(&options.App{
		Title:            "Inkdot",
		Width:            1100,
		Height:           720,
		MinWidth:         720,
		MinHeight:        480,
		BackgroundColour: &options.RGBA{R: 250, G: 250, B: 249, A: 255},
		AssetServer: &assetserver.Options{
			Assets: ui,
			// pasted images are served from the data dir, not the embedded bundle
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !strings.HasPrefix(r.URL.Path, "/img/") {
					http.NotFound(w, r)
					return
				}
				http.ServeFile(w, r, store.ImagePath(r.URL.Path))
			}),
		},
		Bind: []any{store},
		// ProgramName sets the WM class so the dock matches inkdot.desktop
		Linux: &linux.Options{ProgramName: "inkdot", Icon: icon},
	})
	if err != nil {
		log.Fatal(err)
	}
}
