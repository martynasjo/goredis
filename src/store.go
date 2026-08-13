package main

import (
	"sync"
	"time"
)

type entry struct {
	value     string
	expiresAt time.Time
}

func (e entry) isExpired() bool {
	return !e.expiresAt.IsZero() && time.Now().After(e.expiresAt)
}

type Store struct {
	mu       sync.Mutex
	data     map[string]entry
	expiring map[string]struct{}
}

func NewStore() *Store {
	return &Store{
		data:     make(map[string]entry),
		expiring: make(map[string]struct{}),
	}
}

func (s *Store) Set(key, value string, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e := entry{
		value: value,
	}
	if ttl != 0 {
		e.expiresAt = time.Now().Add(ttl)
		s.expiring[key] = struct{}{}
	} else {
		delete(s.expiring, key)
	}

	s.data[key] = e
}

func (s *Store) Get(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.data[key]
	if !ok {
		return "", false
	}
	if e.isExpired() {
		delete(s.data, key)
		delete(s.expiring, key)
		return "", false
	}

	return e.value, true
}

func (s *Store) sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Limiting expiring key sample size to 20 per sweep to keep the mutex lock time reasonable
	const sweepSampleSize = 20
	i := 0
	for key := range s.expiring {
		e, ok := s.data[key]
		if !ok {
			delete(s.expiring, key)
			continue
		}
		if e.isExpired() {
			delete(s.data, key)
			delete(s.expiring, key)
		}
		i++
		if i >= sweepSampleSize {
			return
		}
	}
}

func (s *Store) StartSweeper() {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		s.sweep()
	}
}
