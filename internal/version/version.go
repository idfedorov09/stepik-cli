// Package version reports the build version of the stepik binary.
package version

import "runtime"

// gitVersion is overridden at build time:
//
//	go build -ldflags "-X github.com/idfedorov09/stepik-cli/internal/version.gitVersion=v1.2.3"
var gitVersion = "dev"

// Info describes the binary build.
type Info struct {
	GitVersion string `json:"gitVersion"`
	GoVersion  string `json:"goVersion"`
	Platform   string `json:"platform"`
}

// Get returns build information for the running binary.
func Get() Info {
	return Info{
		GitVersion: gitVersion,
		GoVersion:  runtime.Version(),
		Platform:   runtime.GOOS + "/" + runtime.GOARCH,
	}
}
