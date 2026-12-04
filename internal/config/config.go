// Package config อ่านค่าตั้งต้นของแอปจาก environment variable
package config

import (
	"os"
)

type Config struct {
	DataFile         string
	ProductsDataFile string
	Port             string
}

func Load() (Config, error) {
	cfg := Config{
		DataFile:         os.Getenv("DATA_FILE"),
		ProductsDataFile: os.Getenv("PRODUCTS_DATA_FILE"),
		Port:             os.Getenv("PORT"),
	}
	if cfg.DataFile == "" {
		cfg.DataFile = "data/examples.json"
	}
	if cfg.ProductsDataFile == "" {
		cfg.ProductsDataFile = "data/products.json"
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	return cfg, nil
}
