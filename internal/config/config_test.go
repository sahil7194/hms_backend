package config

import (
	"slices"
	"testing"
)

func TestSplitOrigins(t *testing.T) {
	got := splitOrigins("https://app.example.com/, https://WWW.example.com,http://localhost:4200")
	want := []string{"https://app.example.com", "https://www.example.com", "http://localhost:4200"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
