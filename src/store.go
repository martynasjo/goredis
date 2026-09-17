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
	resolved  bool
	resCh     chan<- []string
	expiresAt time.Time
}

func (b blocker) isExpired() bool {
	return !b.expiresAt.IsZero() && time.Now().After(b.expiresAt)
}

type Store struct {
	mu       sync.Mutex
	data     map[string]entry
	expiring map[string]struct{}
	blocking map[string][]*blocker
}

func NewStore() *Store {
	return &Store{
		data:     make(map[string]entry),
		expiring: make(map[string]struct{}),
		blocking: make(map[string][]*blocker),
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
	listLen := len(e.list)

	s.resolveBlockers(key, e)

	return listLen, nil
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
	listLen := len(e.list)

	s.resolveBlockers(key, e)

	return listLen, nil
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

	return s.lpopLocked(key, count)
}

func (s *Store) BLPop(ttl time.Duration, keys ...string) (<-chan []string, <-chan error) {
	result := make(chan []string, 1)
	done := make(chan error, 1)
	blockerResCh := make(chan []string, 1)

	log.Println(ttl, keys)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, key := range keys {
		list, ok, err := s.lpopLocked(key, 1)
		if err != nil {
			log.Printf("LPOP() err %v\r\n", err)
			done <- err
			return result, done
		}
		if !ok {
			continue
		}

		log.Printf("result <- %v\r\n", []string{key, list[0]})
		result <- []string{key, list[0]}

		return result, done
	}

	self := &blocker{
		resolved: false,
		resCh:    blockerResCh,
	}
	if ttl != 0 {
		self.expiresAt = time.Now().Add(ttl)
	}
	for _, key := range keys {
		log.Println("Creating blockers")
		log.Printf("Storing blocker: %v\r\n", self)
		s.blocking[key] = append(s.blocking[key], self)
	}

	go func() {
		log.Println("BLPOP goroutine")

		var timeout <-chan time.Time
		if ttl != 0 {
			timeout = time.After(ttl)
		}

		var blockerRes []string
		select {
		// It is possible that blockerResCh will receive a value during the acquire
		// of the lock so we set it as nil aftear reading the value.
		case blockerRes = <-blockerResCh:
			blockerResCh = nil
		case <-timeout: // null channel blocks indefiniteley
			blockerRes = []string{}
		}

		s.mu.Lock()

		select {
		case blockerRes = <-blockerResCh:
		default:
		}

		result <- blockerRes

		for _, key := range keys {
			log.Printf("Blocker cleanup started %v\r\n", self)
			left := slices.DeleteFunc(s.blocking[key], func(b *blocker) bool {
				return self == b
			})

			if len(left) == 0 {
				delete(s.blocking, key)
				continue
			}

			s.blocking[key] = left
		}
		s.mu.Unlock()
	}()

	return result, done
}

// Must be called with s.mu lock held
func (s *Store) lpopLocked(key string, count int) ([]string, bool, error) {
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

func (s *Store) resolveBlockers(key string, e entry) {
	blockers, ok := s.blocking[key]
	if !ok {
		return
	}

	for _, b := range blockers {
		if len(e.list) == 0 {
			break
		}
		if b.resolved || b.isExpired() {
			continue
		}

		popped := e.list[0]
		e.list = e.list[1:]

		log.Printf("Blocker: %v Key: %s Result: %s", b, key, popped)
		b.resCh <- []string{key, popped}
		b.resolved = true
	}

	s.data[key] = e
	if len(e.list) == 0 {
		delete(s.data, key)
		delete(s.expiring, key)
	}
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
