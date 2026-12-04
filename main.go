package main

import (
	"embed"
	"github.com/wailsapp/wails/v3/pkg/application"
	"log"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := application.New(application.Options{
		Name:     "TG Cleaner",
		Services: []application.Service{application.NewService(newCleaner())},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:      application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{Title: "TG Cleaner", Width: 1100, Height: 740, MinWidth: 800, MinHeight: 520, URL: "/"})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
