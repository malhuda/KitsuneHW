//go:build linux

package main

import (
	"kitsunehw/internal/collector/linux"
	"kitsunehw/internal/registry"
)

func windowsProviders(r *registry.Registry) {
	r.Add(linux.New())
}
