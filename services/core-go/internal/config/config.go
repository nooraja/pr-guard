package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AppEnv             string
	Port               string
	CORSAllowedOrigins []string
	MaxDiffBytes       int64
	RateLimitRPM       int
	DatabaseURL        string
	RedisAddr          string
	RedisPassword      string
	RedisTLS           bool
	GitHubWebhookSecret string
	GitHubToken        string
	AgentPyURL         string
	AgentSharedToken   string
}

func Load() Config {
	origins := splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173"))
	return Config{
		AppEnv:              getEnv("APP_ENV", "development"),
		Port:                getEnv("CORE_GO_PORT", "8080"),
		CORSAllowedOrigins:  origins,
		MaxDiffBytes:        getEnvInt64("MAX_DIFF_BYTES", 262144),
		RateLimitRPM:        getEnvInt("RATE_LIMIT_RPM", 60),
		DatabaseURL:         strings.TrimSpace(os.Getenv("DATABASE_URL")),
		RedisAddr:           strings.TrimSpace(os.Getenv("REDIS_ADDR")),
		RedisPassword:       os.Getenv("REDIS_PASSWORD"),
		RedisTLS:            getEnvBool("REDIS_TLS", false),
		GitHubWebhookSecret: os.Getenv("GITHUB_WEBHOOK_SECRET"),
		GitHubToken:         os.Getenv("GITHUB_TOKEN"),
		AgentPyURL:          strings.TrimRight(getEnv("AGENT_PY_URL", "http://localhost:8000"), "/"),
		AgentSharedToken:    os.Getenv("AGENT_SHARED_TOKEN"),
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func getEnvInt64(key string, fallback int64) int64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
