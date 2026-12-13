//go:build windows

package main

import (
	"os"

	"kitsunehw/internal/registry"

	"kitsunehw/internal/collector/lhm"
	"kitsunehw/internal/collector/windows"
)

func windowsProviders(r *registry.Registry) {
	r.Add(windows.New())
	// Opt-in: only useful when the user already runs LibreHardwareMonitor with
	// WMI enabled, so the default build makes no extra COM calls.
	if os.Getenv("KITSUNE_LHM") == "1" {
		r.Add(lhm.New())
	}
}
