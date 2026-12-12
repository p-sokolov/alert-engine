package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

type Config struct {
	HTTPAddress       string
	DatabaseURL       string
	TwelveDataAPIKey  string
	TwelveDataBaseURL string
	TwelveDataWSURL   string
}

func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil && !os.IsNotExist(err) {
		return Config{}, err
	}
	config := Config{
		HTTPAddress:       httpAddress(),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		TwelveDataAPIKey:  os.Getenv("TWELVE_DATA_API_KEY"),
		TwelveDataBaseURL: os.Getenv("TWELVE_DATA_BASE_URL"),
		TwelveDataWSURL:   os.Getenv("TWELVE_DATA_WS_URL"),
	}
	return config, nil
}

// Railway provides PORT automatically. HTTP_ADDR remains supported for local
// development and takes precedence when explicitly configured.
func httpAddress() string {
	if value := os.Getenv("HTTP_ADDR"); value != "" {
		return value
	}
	if value := os.Getenv("PORT"); value != "" {
		return ":" + value
	}
	return ":8080"
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// loadDotEnv intentionally supports only the simple KEY=VALUE format used by
// this project. Existing environment variables always take precedence.
func loadDotEnv(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) == "" {
			return fmt.Errorf("invalid .env line")
		}
		key = strings.TrimSpace(key)
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, strings.TrimSpace(value))
		}
	}
	return scanner.Err()
}
