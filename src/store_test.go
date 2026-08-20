package main

import (
	"testing"
	"time"
)

func TestStoreSetGet(t *testing.T) {
	key := "foo"
	value := "bar"
	store := NewStore()

	store.SetString(key, value, 0)
	got, ok, err := store.GetString(key)

	if !ok || got != value || err != nil {
		t.Errorf("Get(%q) = %q, %t, %v; want %q, %v, %v", key, got, ok, err, value, true, nil)
	}
}

func TestStoreExpiryNotElapsed(t *testing.T) {
	key := "foo"
	value := "bar"
	store := NewStore()

	store.SetString(key, value, 50*time.Millisecond)
	got, ok, err := store.GetString(key)

	if !ok || got != value || err != nil {
		t.Errorf("Get(%q) = %q, %t, %v; want %q, %t, %v", key, got, ok, err, value, true, nil)
	}
}

func TestStoreExpiryElapsed(t *testing.T) {
	key := "foo"
	value := "bar"
	store := NewStore()

	store.SetString(key, value, 50*time.Millisecond)

	time.Sleep(100 * time.Millisecond)

	got, ok, err := store.GetString(key)

	if ok || got != "" || err != nil {
		t.Errorf("Get(%q) = %q, %t, %v; want %q, %t, %v", key, got, ok, err, "", false, nil)
	}
}

func TestSweepDeletesExpired(t *testing.T) {
	key := "foo"
	value := "bar"
	store := NewStore()

	store.SetString(key, value, 10*time.Millisecond)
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

	store.SetString(key, value, 0)
	store.SetString("expiring", "val", 10*time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	store.sweep()

	if len(store.data) != 1 {
		t.Errorf("len(store.data) = %d; want %d", len(store.data), 1)
	}

	got, ok, err := store.GetString(key)

	if !ok || got != value || err != nil {
		t.Errorf("Get(%q) = %q, %t, %v; want %q, %t, %v", key, got, ok, err, value, true, nil)
	}
}
