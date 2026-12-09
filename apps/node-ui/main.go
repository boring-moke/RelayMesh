package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"log"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/relaymesh/relaymesh/internal/service"
	"github.com/relaymesh/relaymesh/pkg/buildinfo"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	var (
		showVersion = flag.Bool("version", false, "Print version information and exit")
		configPath  = flag.String("config", "", "Path to shared persistent node-config.json")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println(buildinfo.String("node-ui"))
		return
	}

	dataDir := service.DefaultDataDir()
	cfgPath := *configPath
	if cfgPath == "" {
		cfgPath = service.DefaultConfigPath(dataDir)
	} else {
		dataDir = filepath.Dir(cfgPath)
	}

	// Pure Native Wails v2 Desktop UI Controller (Zero Electron, Zero in-process tunnel).
	// All tunnel traffic and OS service execution run strictly inside the independent relaymesh-node-service binary.
	agentApp := NewAgentApp(dataDir, cfgPath)

	err := wails.Run(&options.App{
		Title:              "RelayMesh Node",
		Width:              1060,
		Height:             720,
		MinWidth:           880,
		MinHeight:          620,
		DisableResize:      false,
		Frameless:          false,
		StartHidden:        false,
		LogLevel:           logger.INFO,
		LogLevelProduction: logger.ERROR,
		BackgroundColour:   &options.RGBA{R: 9, G: 11, B: 16, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup: agentApp.startup,
		OnDomReady: func(ctx context.Context) {
			wailsruntime.WindowCenter(ctx)
			wailsruntime.WindowShow(ctx)
			wailsruntime.WindowUnminimise(ctx)
			agentApp.emitAll()
		},
		OnShutdown: agentApp.shutdown,
		Bind: []any{
			agentApp,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                windows.Dark,
		},
	})
	if err != nil {
		log.Fatalf("RelayMesh Node UI startup error: %v", err)
	}
}
