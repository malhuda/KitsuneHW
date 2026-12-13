//go:build darwin

package main

import "runtime"

func osName() string { return "darwin" }
func arch() string   { return runtime.GOARCH }
