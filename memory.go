package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// CallerMemory is what the assistant remembers about one caller across
// calls. The store is keyed by a hash of the phone number so the file
// itself never contains raw numbers.
type CallerMemory struct {
	Summary   string    `json:"summary"`
	CallCount int       `json:"call_count"`
	LastCall  time.Time `json:"last_call"`
	UpdatedAt time.Time `json:"updated_at"`
}

type MemoryStore struct {
	mu   sync.Mutex
	path string
	data map[string]*CallerMemory
}

func callerKey(phone string) string {
	sum := sha256.Sum256([]byte(normalizePhone(phone)))
	return hex.EncodeToString(sum[:])
}

func NewMemoryStore(path string) (*MemoryStore, error) {
	if path == "" {
		path = filepath.Join("data", "caller-memory.json")
	}
	s := &MemoryStore{path: path, data: make(map[string]*CallerMemory)}
	raw, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(raw, &s.data)
		if s.data == nil {
			s.data = make(map[string]*CallerMemory)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return s, nil
}

func (s *MemoryStore) Get(phone string) *CallerMemory {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.data[callerKey(phone)]
	if !ok {
		return nil
	}
	cp := *m
	return &cp
}

// RecordCall merges a finished call's summary into the caller's memory
// and persists it atomically (write temp file, then rename).
func (s *MemoryStore) RecordCall(phone, summary string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := callerKey(phone)
	m, ok := s.data[key]
	if !ok {
		m = &CallerMemory{}
		s.data[key] = m
	}
	if strings.TrimSpace(summary) != "" {
		m.Summary = strings.TrimSpace(summary)
	}
	m.CallCount++
	now := time.Now()
	m.LastCall = now
	m.UpdatedAt = now
	return s.saveLocked()
}

func (s *MemoryStore) Forget(phone string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := callerKey(phone)
	if _, ok := s.data[key]; !ok {
		return false
	}
	delete(s.data, key)
	_ = s.saveLocked()
	return true
}

func (s *MemoryStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Context renders the memory as a short block for the system prompt.
func (m *CallerMemory) Context() string {
	if m == nil || strings.TrimSpace(m.Summary) == "" {
		return ""
	}
	return "\n\nIngatan dari panggilan sebelumnya dengan orang ini (" +
		"pernah menelepon " + itoa(m.CallCount) + " kali): " + m.Summary +
		"\nGunakan ingatan ini secara alami bila relevan, jangan menyebut bahwa ini catatan."
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
