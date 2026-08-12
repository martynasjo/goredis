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
