// Yuz Imager downloads operating system images from a signed list and writes them to USB drives.
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if helperMain() { // on Windows, the elevated copy that writes a drive for the app (see elevate_windows.go)
		return
	}
	startLog()
	app := NewApp()
	err := wails.Run(&options.App{
		Title:            "Yuz Imager",
		Width:            720,
		Height:           520,
		DisableResize:    true, // a fixed size; with DisableZoom the green button does nothing
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 28, G: 28, B: 30, A: 255},
		OnStartup:        app.startup,
		// an image dropped on the window becomes the local file; the page never opens it itself
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: true},
		Bind:        []any{app},
		Mac: &mac.Options{
			TitleBar:             mac.TitleBarHiddenInset(),
			DisableZoom:          true,
			WebviewIsTransparent: true,
			About:                &mac.AboutInfo{Title: "Yuz Imager", Message: "Downloads operating system images and writes them to USB drives."},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
