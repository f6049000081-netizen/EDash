// Package kybtest has an in-memory document store and a stand-in malware scanner, for tests only.
package kybtest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"

	"superapp/backend/internal/kyb"
)

type MemStore struct {
	mu      sync.Mutex
	Objects map[string][]byte
}

func NewMemStore() *MemStore { return &MemStore{Objects: map[string][]byte{}} }

func (m *MemStore) Put(_ context.Context, key string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Objects[key] = append([]byte(nil), data...)
	return nil
}

func (m *MemStore) Get(_ context.Context, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.Objects[key]
	if !ok {
		return nil, errors.New("kybtest: no such object")
	}
	return append([]byte(nil), b...), nil
}

func (m *MemStore) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.Objects, key)
	return nil
}

// Photo is a minimal file that passes the JPEG check, with filler so it clears the minimum size.
// Different seeds give different files.
func Photo(seed string) []byte {
	b := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, []byte(seed)...)
	for len(b) < 2048 {
		b = append(b, byte(len(b)))
	}
	return b
}

// EICAR is the standard antivirus test file: harmless, and every scanner reports it.
const EICAR = `X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*`

// Scanner stands in for ClamAV: it finds EICAR anywhere in a file, and fails while Down is set.
type Scanner struct {
	mu    sync.Mutex
	Down  bool
	Scans int
}

func (s *Scanner) Scan(_ context.Context, data []byte) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Scans++
	if s.Down {
		return "", fmt.Errorf("%w: test scanner is down", kyb.ErrScanUnavailable)
	}
	if bytes.Contains(data, []byte(EICAR)) {
		return "Eicar-Test-Signature", nil
	}
	return "", nil
}

func (s *Scanner) SetDown(down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Down = down
}
