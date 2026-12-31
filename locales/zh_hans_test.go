package locales_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPackagedTemplateMatchesSource(t *testing.T) {
	src, err := os.ReadFile("zh-Hans.json")
	if err != nil {
		t.Fatalf("read source language file: %v", err)
	}
	tpl, err := os.ReadFile(filepath.Join("..", "resources", "data", "locales", "zh-Hans.json"))
	if err != nil {
		t.Fatalf("read packaged template: %v", err)
	}
	if string(src) != string(tpl) {
		t.Fatalf("resources/data/locales/zh-Hans.json differs from locales/zh-Hans.json")
	}
}
