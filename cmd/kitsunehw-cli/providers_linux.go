//go:build linux

package main

import (
	"kitsunehw/internal/collector/linux"
	"kitsunehw/internal/registry"
)

func platformProviders(r *registry.Registry) {
	r.Add(linux.New())
}

func platformNote() string { return "linux procfs/sysfs collectors" }
