package main

import (
	"os"
	"strings"
	"testing"
)

func TestNativeClientsAreCurrent(t *testing.T) {
	for l, path := range targets {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.ReplaceAll(string(b), "\r\n", "\n") != generate(lang(l)) {
			t.Errorf("%s is stale, run go generate ./internal/bridge", path)
		}
	}
}
