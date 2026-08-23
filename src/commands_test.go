package main

import "testing"

func TestLPopReturnsNullBulkOnMissingKey(t *testing.T) {
	store := NewStore()
	nullBulkResp := "$-1\r\n"

	cmd := Command{
		name: "LPOP",
		args: []string{"missinglist"},
	}

	result := executeCommand(cmd, store)
	if result != nullBulkResp {
		t.Fatalf("command LPOP returned %q; want %q", result, nullBulkResp)
	}
}

func TestLPopWithCountReturnsNullArrayOnMissingKey(t *testing.T) {
	store := NewStore()
	nullArrayResp := "*-1\r\n"

	cmd := Command{
		name: "LPOP",
		args: []string{"missinglist", "1"},
	}

	result := executeCommand(cmd, store)
	if result != nullArrayResp {
		t.Fatalf("command LPOP returned %q; want %q", result, nullArrayResp)
	}
}

func TestLRangeOnMissingKey(t *testing.T) {
	store := NewStore()
	emptyArrayResp := "*0\r\n"

	cmd := Command{
		name: "LRANGE",
		args: []string{"missinglist", "0", "1"},
	}

	result := executeCommand(cmd, store)
	if result != emptyArrayResp {
		t.Fatalf("command LRANGE returned %q; want %q", result, emptyArrayResp)
	}
}

func TestLPopWrongTypeMessage(t *testing.T) {
	store := NewStore()
	wrongTypeErrorResp := "-WRONGTYPE Operation against a key holding the wrong kind of value\r\n"

	setCmd := Command{
		name: "SET",
		args: []string{"key", "val"},
	}
	executeCommand(setCmd, store)

	lpopCmd := Command{
		name: "LPOP",
		args: []string{"key", "0"},
	}
	result := executeCommand(lpopCmd, store)
	if result != wrongTypeErrorResp {
		t.Fatalf("command LPOP returned %q; want %q", result, wrongTypeErrorResp)
	}
}
