//go:build windows

package main

import (
	"os"

	"kitsunehw/internal/domain"
	"kitsunehw/internal/registry"

	"kitsunehw/internal/collector/lhm"
	"kitsunehw/internal/collector/windows"
)

func platformProviders(r *registry.Registry) {
	r.Add(windows.New())
	if os.Getenv("KITSUNE_LHM") == "1" {
		r.Add(lhm.New())
	}
}

func platformNote() string { return "windows native collectors" }

var (
	_ domain.Provider = windows.New()
	_ domain.Provider = lhm.New()
)
