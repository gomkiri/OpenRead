package config

import "os"

// Config holds runtime configuration. Every field is populated from the
// environment with a sensible self-hosted default.
type Config struct {
	Port            string
	DBPath          string
	DataDir         string
	DeepSeekAPIKey  string
	DeepSeekModel   string
	DeepSeekBaseURL string
	VolcAccessKey   string
	VolcSecretKey   string
}

// Load reads configuration from the environment. Unset variables fall back to
// defaults so a fresh checkout runs without any setup.
func Load() (Config, error) {
	cfg := Config{
		Port:            envOr("OPENREAD_PORT", "8080"),
		DBPath:          envOr("OPENREAD_DB", "openread.db"),
		DataDir:         envOr("OPENREAD_DATA_DIR", "./data"),
		DeepSeekAPIKey:  os.Getenv("DEEPSEEK_API_KEY"),
		DeepSeekModel:   envOr("DEEPSEEK_MODEL", "deepseek-flash"),
		DeepSeekBaseURL: envOr("DEEPSEEK_BASE_URL", "https://api.deepseek.com"),
		VolcAccessKey:   os.Getenv("VOLC_ACCESS_KEY"),
		VolcSecretKey:   os.Getenv("VOLC_SECRET_KEY"),
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
