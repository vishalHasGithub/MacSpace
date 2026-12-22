package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend
var frontendAssets embed.FS

//go:embed resources/rules/*.json
var rulesAssets embed.FS

func main() {
	distFS, err := fs.Sub(frontendAssets, "frontend")
	if err != nil {
		log.Fatal(err)
	}

	svc := NewMacSpaceService(rulesAssets)

	app := application.New(application.Options{
		Name:        "MacSpace",
		Description: "Understand. Review. Reclaim. Offline, privacy-first macOS storage manager.",
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(distFS),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	svc.attachApp(app)

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "MacSpace",
		Width:            1240,
		Height:           800,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: application.NewRGBA(246, 246, 248, 255),
		URL:              "/",
		Mac: application.MacWindow{
			Backdrop: application.MacBackdropNormal,
			TitleBar: application.MacTitleBarHiddenInset,
		},
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
