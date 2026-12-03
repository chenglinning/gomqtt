package main

import (
	"fmt"
	"log"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Name    string   `yaml:"name"`
	Version string   `yaml:"version"`
	Port    int      `yaml:"port"`
	Debug   bool     `yaml:"debug"`
	Tags    []string `yaml:"tags"`
	Database struct {
		Host     string `yaml:"host"`
		Port     int    `yaml:"port"`
		User     string `yaml:"user"`
		Password string `yaml:"password"`
	} `yaml:"database"`
}

func main() {
	data := `
name: myapp
version: 1.0.0
port: 8080
debug: true
tags:
  - web
  - api
database:
  host: localhost
  port: 5432
  user: admin
  password: secret
`

	var cfg Config
	if err := yaml.Unmarshal([]byte(data), &cfg); err != nil {
		log.Fatalf("解析失败: %v", err)
	}

	fmt.Printf("%+v\n", cfg)
	fmt.Println("DB Host:", cfg.Database.Host)
}