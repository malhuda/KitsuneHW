//go:build darwin

package main

import (
	"kitsunehw/internal/collector/darwin"
	"kitsunehw/internal/registry"
)

// windowsProviders keeps the shared entry-point name from main.go; on darwin it
// registers the native macOS provider.
func windowsProviders(r *registry.Registry) {
	r.Add(darwin.New())
}
