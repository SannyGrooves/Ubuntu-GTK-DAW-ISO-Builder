//go:build !linux

package main

import "github.com/wailsapp/wails/v2/pkg/options/linux"

// platformOptions has nothing to add on Windows; the Linux window options live in platform_linux.go.
func platformOptions() *linux.Options { return nil }
