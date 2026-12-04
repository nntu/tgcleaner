package main

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"rsc.io/qr"
	"strings"
	"testing"
	"tgcleaner/internal/core"
)

func TestConfigAndCredentials(t *testing.T) {
	dir := t.TempDir()
	s := &CleanerService{dir: dir, state: State{Phase: "offline"}}
	if s.hasSavedSession() {
		t.Fatal("expected no saved session in empty dir")
	}

	const validHash = "0123456789abcdef0123456789abcdef"
	s.saveConfig(12345, validHash)
	if !s.state.HasSavedConfig || s.state.SavedAPIID != 12345 {
		t.Fatalf("unexpected state after saveConfig: %+v", s.state)
	}

	s2 := &CleanerService{dir: dir, state: State{Phase: "offline"}}
	s2.loadConfig()
	if !s2.state.HasSavedConfig || s2.cfg.APIID != 12345 || s2.cfg.APIHash != validHash {
		t.Fatalf("loadConfig failed: %+v", s2.cfg)
	}

	id, hash, err := s2.resolveCredentials(0, "")
	if err != nil || id != 12345 || hash != validHash {
		t.Fatalf("resolveCredentials fallback failed: id=%d err=%v", id, err)
	}

	if _, _, err := (&CleanerService{dir: dir}).resolveCredentials(0, "short"); err == nil {
		t.Fatal("expected error for invalid credentials")
	}

	if err := os.WriteFile(filepath.Join(dir, "session.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if !s2.hasSavedSession() {
		t.Fatal("expected hasSavedSession true when config and session.json exist")
	}
}

func TestQREncodeDataURL(t *testing.T) {
	code, err := qr.Encode("tg://login?token=testtoken", qr.M)
	if err != nil {
		t.Fatalf("qr.Encode failed: %v", err)
	}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG())
	if !strings.HasPrefix(dataURL, "data:image/png;base64,") || len(dataURL) < 100 {
		t.Fatalf("unexpected QR data URL: %s", dataURL)
	}
}

func TestAccountScopedWhitelistAndProtect(t *testing.T) {
	dir := t.TempDir()
	s := &CleanerService{
		dir:       dir,
		accountID: 999,
		allow:     map[string]bool{},
		state: State{
			Phase: "ready",
			Chats: []core.Chat{
				{ID: "101", Category: "suspect", Reason: "Keyword: airdrop"},
			},
		},
	}
	if err := s.Protect([]string{"101"}); err != nil {
		t.Fatalf("Protect failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "whitelist_999.json")); err != nil {
		t.Fatalf("expected account-scoped whitelist file: %v", err)
	}
	c := s.state.Chats[0]
	if !c.Protected || c.Category != "protected" || c.Reason != "" {
		t.Fatalf("unexpected chat state after Protect: %+v", c)
	}
}

func TestWithFloodWaitAndCancelOperation(t *testing.T) {
	s := &CleanerService{state: State{Phase: "ready"}}
	if err := s.CancelOperation(); err == nil {
		t.Fatal("expected error when no operation is running")
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.busy = true
	s.opCancel = cancel
	if err := s.CancelOperation(); err != nil {
		t.Fatalf("CancelOperation failed: %v", err)
	}
	if ctx.Err() == nil {
		t.Fatal("expected operation context to be cancelled")
	}

	sentinel := errors.New("rpc error")
	if err := s.withFloodWait(context.Background(), "cleaning", func() error { return sentinel }); !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
}

func TestSortChatsPriority(t *testing.T) {
	rows := []core.Chat{
		{ID: "1", Category: "protected"},
		{ID: "2", Category: "normal"},
		{ID: "3", Category: "suspect"},
		{ID: "4", Category: "spam"},
		{ID: "5", Category: "deleted"},
	}
	sortChats(rows)
	want := []string{"deleted", "spam", "suspect", "normal", "protected"}
	for i, w := range want {
		if rows[i].Category != w {
			t.Fatalf("index %d: got %s want %s", i, rows[i].Category, w)
		}
	}
}

func TestDefaultCredentialsFallback(t *testing.T) {
	origID, origHash := defaultAPIID, defaultAPIHash
	defer func() {
		defaultAPIID, defaultAPIHash = origID, origHash
	}()

	defaultAPIID = "777888"
	defaultAPIHash = "abcdef0123456789abcdef0123456789"
	s := &CleanerService{dir: t.TempDir()}
	id, hash, err := s.resolveCredentials(0, "")
	if err != nil || id != 777888 || hash != defaultAPIHash {
		t.Fatalf("expected default credentials fallback, got id=%d err=%v", id, err)
	}
}

func TestKeywordsManagement(t *testing.T) {
	dir := t.TempDir()
	s := &CleanerService{dir: dir}
	s.loadKeywords()
	if len(s.state.Keywords) == 0 {
		t.Fatal("expected default keywords")
	}
	if err := s.SetKeywords([]string{"  VIP88 ", "vip88", "Nạp Xu", ""}); err != nil {
		t.Fatalf("SetKeywords failed: %v", err)
	}
	if len(s.state.Keywords) != 2 || s.state.Keywords[0] != "vip88" || s.state.Keywords[1] != "nạp xu" {
		t.Fatalf("unexpected normalized keywords: %+v", s.state.Keywords)
	}
	s2 := &CleanerService{dir: dir}
	s2.loadKeywords()
	if len(s2.state.Keywords) != 2 {
		t.Fatalf("expected persisted keywords, got %+v", s2.state.Keywords)
	}
	if err := s2.ResetKeywords(); err != nil {
		t.Fatalf("ResetKeywords failed: %v", err)
	}
	if len(s2.state.Keywords) != len(core.DefaultSuspectKeywords()) {
		t.Fatalf("expected reset to defaults, got %d", len(s2.state.Keywords))
	}
}

func TestErrorLogs(t *testing.T) {
	dir := t.TempDir()
	s := &CleanerService{dir: dir}
	if logs, err := s.GetLogs(); err != nil || logs != "" {
		t.Fatalf("expected empty logs, got %q err=%v", logs, err)
	}
	s.logError("scan", errors.New("network timeout"))
	logs, err := s.GetLogs()
	if err != nil || !strings.Contains(logs, "[scan] network timeout") {
		t.Fatalf("unexpected logs: %q err=%v", logs, err)
	}
	if err := s.ClearLogs(); err != nil {
		t.Fatalf("ClearLogs failed: %v", err)
	}
	if logs, err := s.GetLogs(); err != nil || logs != "" {
		t.Fatalf("expected cleared logs, got %q err=%v", logs, err)
	}
}
