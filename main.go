// Command isobuilder is the desktop app (Wails v2, decision D-001). The UI lives in frontend/app
// and talks to the Go engine through the methods of App (app.go).
package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"isobuilder/internal/version"
)

//go:embed all:frontend/app
var embedded embed.FS

func main() {
	assets, err := fs.Sub(embedded, "frontend/app")
	if err != nil {
		log.Fatal(err)
	}
	app := NewApp()
	err = wails.Run(&options.App{
		Title:     version.AppName,
		Width:     1180,
		Height:    800,
		MinWidth:  960,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup: app.startup,
		Bind:      []interface{}{app},
		Linux:     platformOptions(),
	})
	if err != nil {
		log.Fatal(err)
	}
}
