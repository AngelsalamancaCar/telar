// Package config resolves the local runtime settings for the telar server
// (listen address, persisted user preferences). Unlike storyforge's
// env-driven config, this is a local CLI tool — flags are the only input.
package config

import "fmt"

type Config struct {
	// Addr is the HTTP listen address, e.g. "127.0.0.1:8787".
	Addr string
}

// Load resolves Config from the given port.
func Load(port int) Config {
	return Config{Addr: fmt.Sprintf("127.0.0.1:%d", port)}
}
