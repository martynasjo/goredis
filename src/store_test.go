package main

import (
	"errors"
	"slices"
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

func TestRPushCreatesList(t *testing.T) {
	store := NewStore()

	n, err := store.RPush("list", "a")
	if err != nil {
		t.Fatalf("RPush() error = %v; want nil", err)
	}
	if n != 1 {
		t.Errorf("RPush() = %d; want 1", n)
	}

	got, err := store.LRange("list", 0, -1)
	if err != nil {
		t.Fatalf("LRange() error = %v; want nil", err)
	}
	if !slices.Equal(got, []string{"a"}) {
		t.Errorf("LRange() = %v; want [a]", got)
	}
}

func TestRPushAppendsToTail(t *testing.T) {
	store := NewStore()

	store.RPush("list", "a")
	n, err := store.RPush("list", "b")
	if err != nil {
		t.Fatalf("RPush() error = %v; want nil", err)
	}
	if n != 2 {
		t.Errorf("RPush() = %d; want 2", n)
	}

	got, _ := store.LRange("list", 0, -1)
	if !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("LRange() = %v; want [a b]", got)
	}
}

func TestRPushMultipleInOneCall(t *testing.T) {
	store := NewStore()

	n, err := store.RPush("list", "a", "b", "c")
	if err != nil {
		t.Fatalf("RPush() error = %v; want nil", err)
	}
	if n != 3 {
		t.Errorf("RPush() = %d; want 3", n)
	}

	got, _ := store.LRange("list", 0, -1)
	if !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("LRange() = %v; want [a b c]", got)
	}
}

func TestRPushWrongType(t *testing.T) {
	store := NewStore()
	store.SetString("str", "bar", 0)

	n, err := store.RPush("str", "a")
	if !errors.Is(err, ErrWrongType) {
		t.Errorf("RPush() error = %v; want ErrWrongType", err)
	}
	if n != 0 {
		t.Errorf("RPush() = %d; want 0", n)
	}
}

func TestRPushOnExpired(t *testing.T) {
	store := NewStore()
	store.SetString("str", "val", 50*time.Millisecond)
	time.Sleep(100 * time.Millisecond)

	n, err := store.RPush("str", "val")
	if err != nil {
		t.Fatalf("RPush() error = %v; want nil", err)
	}
	if n != 1 {
		t.Errorf("RPush() = %d; want 1", n)
	}

	got, err := store.LRange("str", 0, -1)
	if err != nil {
		t.Fatalf("LRange() error = %v; want nil", err)
	}
	if !slices.Equal(got, []string{"val"}) {
		t.Errorf("LRange() = %v; want [val]", got)
	}
}
