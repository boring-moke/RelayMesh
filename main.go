package main

import (
	"context"
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
		Title:              "RelayMesh",
		Width:              1440,
		Height:             900,
		MinWidth:           960,
		MinHeight:          680,
		DisableResize:      false,
		Frameless:          false,
		StartHidden:        false,
		LogLevel:           logger.INFO,
		LogLevelProduction: logger.ERROR,
		BackgroundColour:   &options.RGBA{R: 9, G: 11, B: 16, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup: app.startup,
		OnDomReady: func(ctx context.Context) {
			wailsruntime.WindowCenter(ctx)
			wailsruntime.WindowShow(ctx)
			wailsruntime.WindowUnminimise(ctx)
			app.emitWails("nodes:snapshot", app.ListNodes())
			app.emitWails("cluster:stats", app.GetClusterStats())
			app.emitWails("catalog:updated", app.GetCatalogState())
			app.emitWails("apptunnels:changed", app.ListAppTunnels())
		},
		OnShutdown: app.shutdown,
		Bind: []any{
			app,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                windows.Dark,
		},
	})
	if err != nil {
		log.Fatalf("RelayMesh startup error: %v", err)
	}
}
