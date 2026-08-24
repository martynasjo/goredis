package main

import (
	"errors"
	"log"
	"slices"
	"sync"
	"time"
)

type valueKind int

const (
	kindString valueKind = iota
	kindList
)

var ErrWrongType = errors.New("wrong type")

type entry struct {
	kind      valueKind
	str       string
	list      []string
	expiresAt time.Time
}

func (e entry) isExpired() bool {
	return !e.expiresAt.IsZero() && time.Now().After(e.expiresAt)
}

type blocker struct {
	callback  func()
	result    chan<- []string
	expiresAt time.Time
}

func (b blocker) isExpired() bool {
	return !b.expiresAt.IsZero() && time.Now().After(b.expiresAt)
}

type Store struct {
	mu       sync.Mutex
	data     map[string]entry
	expiring map[string]struct{}
	blocking map[string][]blocker
}

func NewStore() *Store {
	return &Store{
		data:     make(map[string]entry),
		expiring: make(map[string]struct{}),
		blocking: make(map[string][]blocker),
	}
}

func (s *Store) SetString(key, value string, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e := entry{
		kind: kindString,
		str:  value,
	}
	if ttl != 0 {
		e.expiresAt = time.Now().Add(ttl)
		s.expiring[key] = struct{}{}
	} else {
		delete(s.expiring, key)
	}

	s.data[key] = e
}

func (s *Store) GetString(key string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.getEntry(key)
	if !ok {
		return "", false, nil
	}
	if e.kind != kindString {
		return "", false, ErrWrongType
	}

	return e.str, true, nil
}

func (s *Store) RPush(key string, values ...string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.getEntry(key)
	if !ok {
		e = entry{
			kind: kindList,
			list: make([]string, 0),
		}
	}
	if e.kind != kindList {
		return 0, ErrWrongType
	}

	e.list = append(e.list, values...)
	s.data[key] = e

	go s.resolveBlocker(key)

	return len(e.list), nil
}

func (s *Store) LPush(key string, values ...string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.getEntry(key)
	if !ok {
		e = entry{
			kind: kindList,
			list: make([]string, 0),
		}
	}
	if e.kind != kindList {
		return 0, ErrWrongType
	}

	newList := make([]string, len(values), len(values)+len(e.list))
	for i := range values {
		newList[i] = values[len(values)-i-1]
	}
	newList = append(newList, e.list...)
	e.list = newList
	s.data[key] = e

	go s.resolveBlocker(key)

	return len(e.list), nil
}

func (s *Store) LRange(key string, start, end int) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.getEntry(key)
	if !ok {
		return []string{}, nil
	}
	if e.kind != kindList {
		return []string{}, ErrWrongType
	}

	if start < 0 {
		start = len(e.list) + start
	}
	if end < 0 {
		end = len(e.list) + end
	}
	end++

	start = max(0, min(start, len(e.list)))
	end = max(0, min(end, len(e.list)))

	if start >= end {
		return []string{}, nil
	}

	return slices.Clone(e.list[start:end]), nil
}

func (s *Store) LLen(key string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.getEntry(key)
	if !ok {
		return 0, nil
	}
	if e.kind != kindList {
		return 0, ErrWrongType
	}

	return len(e.list), nil
}

func (s *Store) LPop(key string, count int) ([]string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.getEntry(key)
	if !ok {
		return []string{}, false, nil
	}
	if e.kind != kindList {
		return []string{}, false, ErrWrongType
	}

	count = min(count, len(e.list))
	if count == 0 {
		return []string{}, true, nil
	}
	if count == len(e.list) {
		delete(s.data, key)
		delete(s.expiring, key)
		return e.list, true, nil
	}

	result := slices.Clone(e.list[:count])
	clear(e.list[:count])
	e.list = e.list[count:]
	s.data[key] = e

	return result, true, nil
}

func (s *Store) BLPop(ttl time.Duration, keys ...string) (<-chan []string, <-chan error) {
	result := make(chan []string, 1)
	done := make(chan error)

	log.Println(ttl, keys)
	go func() {
		log.Println("BLPOP goroutine")
		for _, key := range keys {
			list, ok, err := s.LPop(key, 1)
			if err != nil {
				log.Printf("LPOP() err %v\r\n", err)
				done <- err
			}
			if !ok {
				continue
			}

			log.Printf("result <- %v\r\n", []string{key, list[0]})
			result <- []string{key, list[0]}

			return // Non blocking - return early
		}

		for _, key := range keys {
			log.Println("Creating blockers")
			b := blocker{
				result: result,
				callback: func() {
					log.Printf("in callback %s\r\n", key)
					list, ok, err := s.LPop(key, 1)
					if err != nil {
						log.Printf("error? %v\r\n", err)
						done <- err
					}
					if !ok {
						// ??
					}

					result <- []string{key, list[0]}
				},
			}
			if ttl != 0 {
				b.expiresAt = time.Now().Add(ttl)
			}

			log.Printf("Storing blocker: %v\r\n", b)
			s.mu.Lock()
			s.blocking[key] = append(s.blocking[key], b)
			s.mu.Unlock()
		}
	}()

	return result, done
}

// Must be called with s.mu lock held
func (s *Store) getEntry(key string) (entry, bool) {
	e, ok := s.data[key]
	if !ok {
		return entry{}, false
	}
	if e.isExpired() {
		delete(s.data, key)
		delete(s.expiring, key)

		return entry{}, false

	}
	return e, true
}

func (s *Store) resolveBlocker(key string) {
	blockers, ok := s.blocking[key]
	if !ok {
		return
	}

	i := 0
	for j, b := range blockers {
		i = j
		if b.isExpired() {
			continue
		}

		log.Printf("blocker callback %v", b)
		b.callback()
		break
	}

	s.mu.Lock()
	if len(s.blocking[key]) == i+1 {
		delete(s.blocking, key)
	} else {
		s.blocking[key] = s.blocking[key][i+1:]
	}
	s.mu.Unlock()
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

	i = 0
	for key, blockers := range s.blocking {
		validBlockers := slices.DeleteFunc(blockers, func(b blocker) bool {
			return b.isExpired()
		})

		if len(validBlockers) == 0 {
			delete(s.blocking, key)
			continue
		}

		s.blocking[key] = validBlockers
	}
}

func (s *Store) StartSweeper() {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		s.sweep()
	}
}
