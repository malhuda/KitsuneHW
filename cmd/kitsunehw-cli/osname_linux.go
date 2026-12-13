//go:build linux

package main

import "runtime"

func osName() string { return "linux" }
func arch() string   { return runtime.GOARCH }
