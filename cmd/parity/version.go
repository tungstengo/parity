package main

import "runtime/debug"

// version is set at release build time:
//
//	go build -ldflags "-X main.version=v0.1.0" ./cmd/parity
//
// A binary from go install reports its module version instead.
var version = ""

func currentVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
