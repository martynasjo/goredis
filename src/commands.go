package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func executeCommand(cmd Command, store *Store) string {

	switch strings.ToUpper(cmd.name) {
	case "PING":
		return simpleString("PONG")
	case "ECHO":
		if len(cmd.args) != 1 {
			return errWrongArgs(cmd.name)
		}
		word := cmd.args[0]

		return bulkString(word)
	case "SET":
		if len(cmd.args) != 2 && len(cmd.args) != 4 {
			return errWrongArgs(cmd.name)
		}

		key := cmd.args[0]
		value := cmd.args[1]
		var ttl time.Duration

		if len(cmd.args) == 4 {

			duration, err := strconv.Atoi(cmd.args[3])

			if err != nil || duration <= 0 {
				return errorReply(Error, fmt.Sprintf("invalid duration '%s'", cmd.args[3]))
			}

			switch strings.ToUpper(cmd.args[2]) {
			case "EX":
				ttl = time.Duration(duration) * time.Second
			case "PX":
				ttl = time.Duration(duration) * time.Millisecond
			default:
				return errorReply(Error, fmt.Sprintf("invalid duration type '%s'", cmd.args[2]))
			}
		}

		store.SetString(key, value, ttl)

		return simpleString("OK")
	case "GET":
		if len(cmd.args) != 1 {
			return errWrongArgs(cmd.name)
		}

		key := cmd.args[0]

		value, ok, err := store.GetString(key)
		if ok && err != nil {
			return bulkString(value)
		}

		if errors.Is(err, ErrWrongType) {
			return errorReply(ErrorWrongType, err.Error())
		}

		return nullBulk()
	default:
		return errorReply(Error, fmt.Sprintf("unknown command '%s'", cmd.name))
	}
}

func errWrongArgs(name string) string {
	return errorReply(Error, fmt.Sprintf("wrong number of arguments for '%s' command", name))
}
