package main

import (
	"strconv"
	"strings"
)

// defaultAPIID and defaultAPIHash can be injected at build time via
// -ldflags "-X main.defaultAPIID=... -X main.defaultAPIHash=..." (e.g. from .env).
var (
	appVersion     = "1.0.0"
	defaultAPIID   string
	defaultAPIHash string
)

func defaultCredentials() (int, string, bool) {
	id, err := strconv.Atoi(strings.TrimSpace(defaultAPIID))
	hash := strings.TrimSpace(defaultAPIHash)
	if err != nil || id <= 0 || len(hash) != 32 {
		return 0, "", false
	}
	return id, hash, true
}
