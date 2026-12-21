package config

import (
	"fmt"
	"os"
)

type Config struct {
	Port            string
	DatabaseURL     string
	BaseURL         string
	UpstashRedisURL string
	TrustProxy      bool
	CORSOrigin      string
}

func Load() (Config, error) {
	cfg := Config{
		Port:            getEnv("PORT", "8080"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		BaseURL:         getEnv("BASE_URL", "http://localhost:8080"),
		UpstashRedisURL: os.Getenv("REDIS_URL"),
		TrustProxy:      os.Getenv("TRUST_PROXY") == "true",
		CORSOrigin:      os.Getenv("CORS_ORIGIN"),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	if cfg.UpstashRedisURL == "" {
		return Config{}, fmt.Errorf("REDIS_URL is required")
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
