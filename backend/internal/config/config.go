package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Port         string
	MongoURI     string
	MongoDB      string
	JWTSecret    string
	AIServiceURL string
	FrontendURL  string // allowed CORS origin
}

// Load reads backend/.env (if present) and then the process environment.
func Load() (*Config, error) {
	_ = godotenv.Load() // not an error if the file is missing (e.g. inside Docker)

	cfg := &Config{
		Port:         get("PORT", "8080"),
		MongoURI:     os.Getenv("MONGO_URI"),
		MongoDB:      get("MONGO_DB", "pharmacy"),
		JWTSecret:    os.Getenv("JWT_SECRET"),
		AIServiceURL: os.Getenv("AI_SERVICE_URL"), // unused until AI integration
		FrontendURL:  get("FRONTEND_URL", "http://localhost:3000"),
	}

	if cfg.MongoURI == "" {
		return nil, fmt.Errorf("MONGO_URI is required")
	}
	return cfg, nil
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
