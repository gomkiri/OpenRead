package config_test

import (
	"testing"

	"openread/internal/config"
)

func TestLoadEnvOverrides(t *testing.T) {
	t.Setenv("OPENREAD_PORT", "9090")
	t.Setenv("OPENREAD_DB", "/tmp/x.db")
	t.Setenv("OPENREAD_DATA_DIR", "/tmp/data")
	t.Setenv("DEEPSEEK_API_KEY", "sk-test")
	t.Setenv("DEEPSEEK_MODEL", "deepseek-chat")
	t.Setenv("DEEPSEEK_BASE_URL", "https://example.test")
	t.Setenv("VOLC_ACCESS_KEY", "ak")
	t.Setenv("VOLC_SECRET_KEY", "sk")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	want := config.Config{
		Port:            "9090",
		DBPath:          "/tmp/x.db",
		DataDir:         "/tmp/data",
		DeepSeekAPIKey:  "sk-test",
		DeepSeekModel:   "deepseek-chat",
		DeepSeekBaseURL: "https://example.test",
		VolcAccessKey:   "ak",
		VolcSecretKey:   "sk",
	}
	if cfg != want {
		t.Fatalf("env not honored: got %+v want %+v", cfg, want)
	}
}
