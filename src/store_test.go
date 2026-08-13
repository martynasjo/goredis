package main

import (
	"testing"
	"time"
)

func TestStoreSetGet(t *testing.T) {
	key := "foo"
	value := "bar"
	store := NewStore()

	store.Set(key, value, 0)
	got, ok := store.Get(key)

	if !ok || got != value {
		t.Errorf("Get(%q) = %q, %v; want %q, %v", key, got, ok, value, true)
	}
}

func TestStoreExpiryNotElapsed(t *testing.T) {
	key := "foo"
	value := "bar"
	store := NewStore()

	store.Set(key, value, 50*time.Millisecond)
	got, ok := store.Get(key)

	if !ok || got != value {
		t.Errorf("Get(%q) = %q, %v; want %q, %v", key, got, ok, value, true)
	}
}

func TestStoreExpiryElapsed(t *testing.T) {
	key := "foo"
	value := "bar"
	store := NewStore()

	store.Set(key, value, 50*time.Millisecond)

	time.Sleep(100 * time.Millisecond)

	got, ok := store.Get(key)

	if ok || got != "" {
		t.Errorf("Get(%q) = %q, %v; want %q, %v", key, got, ok, "", false)
	}
}

func TestSweepDeletesExpired(t *testing.T) {
	key := "foo"
	value := "bar"
	store := NewStore()

	store.Set(key, value, 10*time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	store.sweep()

	if len(store.data) != 0 {
		t.Errorf("len(store.data) = %d; want %d", len(store.data), 0)
	}
}

func TestSweepKeepsPermanent(t *testing.T) {
	key := "foo"
	value := "bar"
	store := NewStore()

	store.Set(key, value, 0)
	store.Set("expiring", "val", 10*time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	store.sweep()

	if len(store.data) != 1 {
		t.Errorf("len(store.data) = %d; want %d", len(store.data), 1)
	}

	got, ok := store.Get(key)

	if !ok || got != value {
		t.Errorf("Get(%q) = %q, %v; want %q, %v", key, got, ok, value, true)
	}
}
