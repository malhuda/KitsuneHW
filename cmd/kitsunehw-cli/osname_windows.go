package main

import (
	"runtime"
)

func osName() string { return "windows" }
func arch() string   { return runtime.GOARCH }
