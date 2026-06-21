package config

import (
	"fmt"
	"os"
	"strings"
)

const Version = "1.0.0"

type Config struct {
	App  AppConfig
	DB   DBConfig
	SMTP SMTPConfig
	HTTP HTTPConfig
}

type AppConfig struct {
	LogLevel string
	Debug    bool
	Version  string
}

type DBConfig struct {
	Host     string
	Port     string
	Name     string
	User     string
	Password string
}

type SMTPConfig struct {
	Host     string
	Port     string
	Username string
	Password string
	From     string
}

type HTTPConfig struct {
	Port         string
	ApiURL       string
	PanelURL     string
	CookieSecure bool
}

func Load() *Config {
	return &Config{
		App: loadAppConfig(),
		DB: DBConfig{
			Host:     requireEnv("DB_HOST"),
			Port:     requireEnv("DB_PORT"),
			Name:     requireEnv("DB_NAME"),
			User:     requireEnv("DB_USER"),
			Password: requireEnv("DB_PASSWORD"),
		},
		SMTP: SMTPConfig{
			Host:     requireEnv("SMTP_HOST"),
			Port:     getEnv("SMTP_PORT", "587"),
			Username: requireEnv("SMTP_USER"),
			Password: requireEnv("SMTP_PASS"),
			From:     requireEnv("SMTP_FROM"),
		},
		HTTP: loadHTTPConfig(),
	}
}

func loadHTTPConfig() HTTPConfig {
	apiURL := requireEnv("API_URL")
	return HTTPConfig{
		Port:         getEnv("SERVER_PORT", "8080"),
		ApiURL:       apiURL,
		PanelURL:     getEnv("PANEL_URL", ""),
		CookieSecure: strings.HasPrefix(apiURL, "https://"),
	}
}

func loadAppConfig() AppConfig {
	debug := os.Getenv("DEBUG") == "true"
	logLevel := os.Getenv("LOG_LEVEL")

	if debug {
		logLevel = "debug"
	} else if logLevel == "" {
		logLevel = "info"
	}

	return AppConfig{
		LogLevel: logLevel,
		Debug:    debug,
		Version:  Version,
	}
}

func requireEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		panic(fmt.Sprintf("required env variable %s is not set", key))
	}
	return v
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
