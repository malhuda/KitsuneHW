// Command kitsunehw is the Wails v3 desktop entry point. It shares the same
// application service as kitsunehw-cli; the frontend only sees narrow typed
// methods on DesktopService.
package main

import (
	"context"
	"embed"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"kitsunehw/internal/app"
	"kitsunehw/internal/collector/mock"
	"kitsunehw/internal/registry"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	reg := registry.New()
	demo := os.Getenv("KITSUNE_DEMO") == "1"
	if demo {
		reg.Add(mock.New())
	} else {
		platformProviders(reg)
	}

	svc := app.New(reg, time.Second)
	stop, err := svc.Start(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	defer stop()

	desktop := &DesktopService{svc: svc, demo: demo}

	wailsApp := application.New(application.Options{
		Name:        "KitsuneHW",
		Description: "Hardware inventory, diagnostics and monitoring",
		Services: []application.Service{
			application.NewService(desktop),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "KitsuneHW",
		Width:            1280,
		Height:           800,
		MinWidth:         640,
		MinHeight:        480,
		BackgroundColour: application.NewRGB(12, 17, 27),
		URL:              "/",
	})

	if err := wailsApp.Run(); err != nil {
		log.Fatal(err)
	}
}

func platformProviders(r *registry.Registry) {
	windowsProviders(r)
}

// reportPath keeps exports inside the user config dir unless absolute.
func reportPath(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return name
	}
	return filepath.Join(dir, "KitsuneHW", name)
}
