package config

import "os"

// Config holds process configuration for the API binary.
type Config struct {
	Port        string
	DatabaseURL string
}

// Load reads configuration from the environment.
func Load(defaultPort string) Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}
	return Config{
		Port:        port,
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
}

// DefaultPort is the local development listen port for this service.
const DefaultPort = "8086"
