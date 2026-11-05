package config_test

import (
	"testing"

	"openread/internal/config"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := config.Load() // 无任何 env
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "8080" || cfg.DBPath != "openread.db" || cfg.DataDir != "./data" {
		t.Fatalf("bad defaults: %+v", cfg)
	}
	if cfg.DeepSeekModel != "deepseek-flash" || cfg.DeepSeekBaseURL != "https://api.deepseek.com" {
		t.Fatalf("bad deepseek defaults: %+v", cfg)
	}
	if cfg.EcdictPath != "" {
		t.Fatalf("bad ecdict default: %+v", cfg)
	}
}
