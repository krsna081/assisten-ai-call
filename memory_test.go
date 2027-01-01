package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMemoryPerCallerIsolationAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mem.json")
	s, err := NewMemoryStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordCall("+62 812-3456-789", "Suka kopi, janji telepon Jumat."); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordCall("628129999999", "Penelepon lain."); err != nil {
		t.Fatal(err)
	}
	// Same caller via JID form resolves to the same memory.
	m := s.Get("628123456789@s.whatsapp.net")
	if m == nil || m.CallCount != 1 || !strings.Contains(m.Summary, "kopi") {
		t.Fatalf("unexpected memory: %+v", m)
	}
	if other := s.Get("628129999999"); other == nil || strings.Contains(other.Summary, "kopi") {
		t.Fatalf("memory leaked across callers: %+v", other)
	}
	// Raw numbers never land in the file (keys are hashed).
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "628123456789") {
		t.Fatal("raw phone number stored in memory file")
	}
	// Reload from disk: memory persists across restarts.
	s2, err := NewMemoryStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if m2 := s2.Get("628123456789"); m2 == nil || m2.CallCount != 1 {
		t.Fatalf("memory did not persist: %+v", m2)
	}
	if !s2.Forget("628123456789") || s2.Get("628123456789") != nil {
		t.Fatal("forget failed")
	}
}

func TestFallbackSummary(t *testing.T) {
	history := []GeminiContent{
		{Role: "user", Parts: []GeminiPart{{Text: "Namaku Budi, besok presentasi"}}},
		{Role: "model", Parts: []GeminiPart{{Text: "Semangat Budi"}}},
	}
	s := fallbackSummary(history, "Ingatan lama.")
	if !strings.Contains(s, "Ingatan lama.") || !strings.Contains(s, "Budi") {
		t.Fatalf("bad fallback summary: %q", s)
	}
	if SummarizeCall(nil, "tetap") != "tetap" {
		t.Fatal("empty history should keep previous memory")
	}
}
