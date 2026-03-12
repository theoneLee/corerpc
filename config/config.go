// Package config holds framework-wide configuration with sensible defaults.
package config

// Config holds all framework configuration.
type Config struct {
	// Transport selects the server transport: "goroutine", "pool", or "reactor".
	Transport string

	// WorkerCount is the number of workers for pool/reactor transports.
	WorkerCount int
}

// Default returns a Config with sensible defaults.
func Default() *Config {
	return &Config{
		Transport:   "goroutine",
		WorkerCount: 64,
	}
}
