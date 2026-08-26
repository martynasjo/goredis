package main

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"sync"
	"testing"
	"time"
)

func storeWithList(t *testing.T) *Store {
	t.Helper()

	store := NewStore()
	if _, err := store.RPush("list", "a", "b", "c"); err != nil {
		t.Fatalf("setup RPush: %v", err)
	}
	return store
}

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
		t.Errorf("LRange() = %v; want %v", got, []string{"val"})
	}
}

func TestLPushMultipleInOneCall(t *testing.T) {
	store := NewStore()

	n, err := store.LPush("list", "a", "b", "c")
	if err != nil {
		t.Fatalf("LPush() error = %v; want nil", err)
	}
	if n != 3 {
		t.Errorf("LPush() = %d; want 3", n)
	}

	got, _ := store.LRange("list", 0, -1)
	if !slices.Equal(got, []string{"c", "b", "a"}) {
		t.Errorf("LRange() = %v; want [c b a]", got)
	}
}

func TestLPushOntoExistingList(t *testing.T) {
	store := storeWithList(t)

	n, err := store.LPush("list", "x", "y")
	if err != nil {
		t.Fatalf("LPush() error = %v; want nil", err)
	}
	if n != 5 {
		t.Errorf("LPush() = %d; want 5", n)
	}

	got, _ := store.LRange("list", 0, -1)
	if !slices.Equal(got, []string{"y", "x", "a", "b", "c"}) {
		t.Errorf("LRange() = %v; want [y x a b c]", got)
	}
}

func TestLPushOnExpired(t *testing.T) {
	store := NewStore()
	store.SetString("key", "val", 10*time.Millisecond)
	time.Sleep(20 * time.Millisecond)

	n, err := store.LPush("key", "a")
	if err != nil {
		t.Fatalf("LPush() error = %v; want nil", err)
	}
	if n != 1 {
		t.Errorf("LPush() = %d; want 1", n)
	}

	got, _ := store.LRange("key", 0, -1)
	if !slices.Equal(got, []string{"a"}) {
		t.Errorf("LRange() = %v; want [a]", got)
	}
}

func TestLRangeIndexes(t *testing.T) {
	tests := []struct {
		name       string
		start, end int
		want       []string
	}{
		{"full range", 0, -1, []string{"a", "b", "c"}},
		{"first only", 0, 0, []string{"a"}},
		{"last only", -1, -1, []string{"c"}},
		{"middle to end", 1, -1, []string{"b", "c"}},
		{"clamp both ends", -100, 100, []string{"a", "b", "c"}},
		{"end past length", 0, 5, []string{"a", "b", "c"}},
		{"start past length", 5, 10, []string{}},
		{"invalid", 2, 0, []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := storeWithList(t)

			got, err := store.LRange("list", tt.start, tt.end)
			if err != nil {
				t.Fatalf("LRange(%d, %d) error = %v; want nil", tt.start, tt.end, err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("LRange(%d, %d) = %v; want %v", tt.start, tt.end, got, tt.want)
			}
		})
	}
}

func TestLRangeOnExpired(t *testing.T) {
	store := NewStore()
	store.SetString("str", "val", 50*time.Millisecond)
	time.Sleep(100 * time.Millisecond)

	got, err := store.LRange("str", 0, 1)
	if err != nil {
		t.Fatalf("LRange(%d, %d) error = %v; want nil", 0, 1, err)
	}
	if !slices.Equal(got, []string{}) {
		t.Errorf("LRange() = %v; want []", got)
	}
}

func TestLRangeMissingKey(t *testing.T) {
	store := NewStore()

	got, err := store.LRange("nope", 0, -1)
	if err != nil {
		t.Fatalf("LRange() error = %v; want nil", err)
	}
	if len(got) != 0 {
		t.Errorf("LRange() = %v; want empty", got)
	}
}

func TestLRangeWrongType(t *testing.T) {
	store := NewStore()
	store.SetString("str", "bar", 0)

	_, err := store.LRange("str", 0, -1)
	if !errors.Is(err, ErrWrongType) {
		t.Errorf("LRange() error = %v; want ErrWrongType", err)
	}
}

func TestConcurrentRPushLRange(t *testing.T) {
	store := NewStore()
	var wg sync.WaitGroup
	n := 100

	wg.Add(2)
	go func() {
		defer wg.Done()
		for range n {
			_, err := store.RPush("list", "value")
			if err != nil {
				t.Errorf("RPush() error = %v", err)
			}
		}
	}()

	go func() {
		defer wg.Done()
		for range n {
			_, err := store.LRange("list", 0, -1)
			if err != nil {
				t.Errorf("LRange() error = %v", err)
			}
		}
	}()

	wg.Wait()

	got, err := store.LRange("list", 0, -1)
	if err != nil {
		t.Fatalf("LRange() error = %v", err)
	}
	if len(got) != n {
		t.Fatalf("len(got) = %d; want %d", len(got), n)
	}
}

func TestLLenOnExistingList(t *testing.T) {
	store := storeWithList(t)

	n, err := store.LLen("list")
	if err != nil {
		t.Fatalf("LLen() error = %v", err)
	}
	actualN := 3
	if n != actualN {
		t.Fatalf("LRange(%s) = %d; want %d", "list", n, actualN)
	}
}

func TestLLenOnMissingKey(t *testing.T) {
	store := NewStore()

	n, err := store.LLen("list")
	if err != nil {
		t.Fatalf("LLen() error = %v", err)
	}
	if n != 0 {
		t.Fatalf("LRange(%s) = %d; want %d", "list", n, 0)
	}
}

func TestLLenWrongType(t *testing.T) {
	store := NewStore()
	store.SetString("list", "val", 0)

	n, err := store.LLen("list")
	if !errors.Is(err, ErrWrongType) {
		t.Errorf("LLen() error = %v; want ErrWrongType", err)
	}
	if n != 0 {
		t.Errorf("LLen() = %d; want 0", n)
	}
}

func TestLLenOnExpiredKey(t *testing.T) {
	store := NewStore()
	store.SetString("list", "val", 10*time.Millisecond)
	time.Sleep(20 * time.Millisecond)

	n, err := store.LLen("list")
	if err != nil {
		t.Fatalf("LLen() error = %v", err)
	}
	if n != 0 {
		t.Fatalf("LRange(%s) = %d; want %d", "list", n, 0)
	}
}

func TestLPopSingle(t *testing.T) {
	store := storeWithList(t)

	got, ok, err := store.LPop("list", 1)
	if err != nil {
		t.Fatalf("LPop() error = %v; want nil", err)
	}
	if !ok {
		t.Fatalf("LPop() ok = false; want true")
	}
	if !slices.Equal(got, []string{"a"}) {
		t.Errorf("LPop() = %v; want [a]", got)
	}

	rest, _ := store.LRange("list", 0, -1)
	if !slices.Equal(rest, []string{"b", "c"}) {
		t.Errorf("remaining = %v; want [b c]", rest)
	}
}

func TestLPopCountLessThanLen(t *testing.T) {
	store := storeWithList(t)

	got, ok, err := store.LPop("list", 2)
	if err != nil {
		t.Fatalf("LPop() error = %v; want nil", err)
	}
	if !ok {
		t.Fatalf("LPop() ok = false; want true")
	}
	if !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("LPop() = %v; want [a b]", got)
	}

	rest, _ := store.LRange("list", 0, -1)
	if !slices.Equal(rest, []string{"c"}) {
		t.Errorf("remaining = %v; want [c]", rest)
	}
}

func TestLPopCountEqualsLenDeletesKey(t *testing.T) {
	store := storeWithList(t)

	got, ok, err := store.LPop("list", 3)
	if err != nil {
		t.Fatalf("LPop() error = %v; want nil", err)
	}
	if !ok {
		t.Fatalf("LPop() ok = false; want true")
	}
	if !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("LPop() = %v; want [a b c]", got)
	}

	if _, exists := store.data["list"]; exists {
		t.Errorf("key still present after emptying list; want deleted")
	}
}

func TestLPopCountExceedsLen(t *testing.T) {
	store := storeWithList(t)

	got, ok, err := store.LPop("list", 100)
	if err != nil {
		t.Fatalf("LPop() error = %v; want nil", err)
	}
	if !ok {
		t.Fatalf("LPop() ok = false; want true")
	}
	if !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("LPop() = %v; want [a b c]", got)
	}

	if _, exists := store.data["list"]; exists {
		t.Errorf("key still present after emptying list; want deleted")
	}
}

func TestLPopZeroCount(t *testing.T) {
	store := storeWithList(t)

	got, ok, err := store.LPop("list", 0)
	if err != nil {
		t.Fatalf("LPop() error = %v; want nil", err)
	}
	if !ok {
		t.Fatalf("LPop() ok = false; want true")
	}
	if len(got) != 0 {
		t.Errorf("LPop() = %v; want empty", got)
	}

	rest, _ := store.LRange("list", 0, -1)
	if !slices.Equal(rest, []string{"a", "b", "c"}) {
		t.Errorf("remaining = %v; want [a b c]", rest)
	}
}

func TestLPopMissingKey(t *testing.T) {
	store := NewStore()

	got, ok, err := store.LPop("nope", 1)
	if err != nil {
		t.Fatalf("LPop() error = %v; want nil", err)
	}
	if ok {
		t.Errorf("LPop() ok = true; want false")
	}
	if len(got) != 0 {
		t.Errorf("LPop() = %v; want empty", got)
	}
}

func TestLPopWrongType(t *testing.T) {
	store := NewStore()
	store.SetString("str", "bar", 0)

	_, ok, err := store.LPop("str", 1)
	if !errors.Is(err, ErrWrongType) {
		t.Errorf("LPop() error = %v; want ErrWrongType", err)
	}
	if ok {
		t.Errorf("LPop() ok = true; want false")
	}
}

func awaitBLPop(t *testing.T, result <-chan []string, errCh <-chan error, within time.Duration) ([]string, error) {
	t.Helper()

	select {
	case got := <-result:
		return got, nil
	case err := <-errCh:
		return nil, err
	case <-time.After(within):
		return nil, fmt.Errorf("BLPop did not return within %v", within)
	}
}

func TestBLPopSingleNonBlocking(t *testing.T) {
	store := storeWithList(t)

	result, errCh := store.BLPop(0, "list")
	got, err := awaitBLPop(t, result, errCh, time.Second)
	if err != nil {
		t.Fatalf("BLPop() error = %v; want nil", err)
	}
	if !slices.Equal(got, []string{"list", "a"}) {
		t.Errorf("BLPop() = %v; want [list a]", got)
	}

	rest, _ := store.LRange("list", 0, -1)
	if !slices.Equal(rest, []string{"b", "c"}) {
		t.Errorf("remaining = %v; want [b c]", rest)
	}
}

func TestBLPopPrefersEarlierKey(t *testing.T) {
	store := NewStore()
	store.RPush("first", "x")
	store.RPush("second", "y")

	result, errCh := store.BLPop(0, "first", "second")
	got, err := awaitBLPop(t, result, errCh, time.Second)
	if err != nil {
		t.Fatalf("BLPop() error = %v; want nil", err)
	}
	if !slices.Equal(got, []string{"first", "x"}) {
		t.Errorf("BLPop() = %v; want [first x]", got)
	}
}

func TestBLPopSkipsEmptyKey(t *testing.T) {
	store := NewStore()
	store.RPush("second", "y")

	result, errCh := store.BLPop(0, "first", "second")
	got, err := awaitBLPop(t, result, errCh, time.Second)
	if err != nil {
		t.Fatalf("BLPop() error = %v; want nil", err)
	}
	if !slices.Equal(got, []string{"second", "y"}) {
		t.Errorf("BLPop() = %v; want [second y]", got)
	}
}

func TestBLPopWrongType(t *testing.T) {
	store := NewStore()
	store.SetString("str", "val", 0)

	result, errCh := store.BLPop(0, "str")
	_, err := awaitBLPop(t, result, errCh, time.Second)
	if !errors.Is(err, ErrWrongType) {
		t.Errorf("BLPop() error = %v; want ErrWrongType", err)
	}
}

func TestBLPopUnblocksOnPush(t *testing.T) {
	store := NewStore()

	result, errCh := store.BLPop(0, "list")

	// time for blocker registration
	time.Sleep(50 * time.Millisecond)

	if _, err := store.RPush("list", "a"); err != nil {
		t.Fatalf("RPush() error = %v", err)
	}

	got, err := awaitBLPop(t, result, errCh, time.Second)
	if err != nil {
		t.Fatalf("BLPop() error = %v; want nil", err)
	}
	if !slices.Equal(got, []string{"list", "a"}) {
		t.Errorf("BLPop() = %v; want [list a]", got)
	}
}

func TestBLPopUnblocksOnPushInFIFO(t *testing.T) {
	store := NewStore()

	result1, errCh1 := store.BLPop(0, "list")
	result2, errCh2 := store.BLPop(0, "list")

	// time for blocker registration
	time.Sleep(50 * time.Millisecond)

	if _, err := store.RPush("list", "a"); err != nil {
		t.Fatalf("RPush() error = %v", err)
	}

	got1, err1 := awaitBLPop(t, result1, errCh1, time.Second)
	log.Println(got1, err1)
	got2, err2 := awaitBLPop(t, result2, errCh2, time.Second)
	if err1 != nil {
		t.Fatalf("first BLPop() error = %v; want nil", err1)
	}
	if !slices.Equal(got1, []string{"list", "a"}) {
		t.Errorf("first BLPop() = %v; want [list a]", got1)
	}
	if err2 == nil {
		t.Fatalf("second BLPop() error = %v; want !nil", err2)
	}
	if got2 != nil {
		t.Errorf("first BLPop() = %v; want nil", got2)
	}
}

func TestBLPopUnblocksMultipleOnPush(t *testing.T) {
	store := NewStore()

	result1, errCh1 := store.BLPop(0, "list")
	result2, errCh2 := store.BLPop(0, "list")

	// time for blocker registration
	time.Sleep(50 * time.Millisecond)

	if _, err := store.RPush("list", "a", "b"); err != nil {
		t.Fatalf("RPush() error = %v", err)
	}

	got1, err1 := awaitBLPop(t, result1, errCh1, time.Second)
	got2, err2 := awaitBLPop(t, result2, errCh2, time.Second)
	if err1 != nil {
		t.Fatalf("first BLPop() error = %v; want nil", err1)
	}
	if !slices.Equal(got1, []string{"list", "a"}) {
		t.Errorf("first BLPop() = %v; want [list a]", got1)
	}
	if err2 != nil {
		t.Fatalf("second BLPop() error = %v; want nil", err2)
	}
	if !slices.Equal(got2, []string{"list", "b"}) {
		t.Errorf("first BLPop() = %v; want [list b]", got2)
	}
}
