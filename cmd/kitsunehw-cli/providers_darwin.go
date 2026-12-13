//go:build darwin

package main

import (
	"kitsunehw/internal/collector/darwin"
	"kitsunehw/internal/domain"
	"kitsunehw/internal/registry"
)

func platformProviders(r *registry.Registry) {
	r.Add(darwin.New())
}

func platformNote() string { return "macOS native collectors (sysctl)" }

var _ domain.Provider = darwin.New()
