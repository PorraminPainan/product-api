package config

import "testing"

func TestLoad(t *testing.T) {
	t.Run("default values", func(t *testing.T) {
		t.Setenv("DATA_FILE", "")
		t.Setenv("PORT", "")
		cfg, err := Load()
		if err != nil || cfg.Port != "8080" || cfg.DataFile != "data/examples.json" {
			t.Fatalf("got %+v, %v", cfg, err)
		}
	})
}
