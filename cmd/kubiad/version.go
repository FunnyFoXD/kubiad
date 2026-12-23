package main

import "runtime/debug"

var version string

// kubiadVersion prefers the version set at link time over the Go module version
func kubiadVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
