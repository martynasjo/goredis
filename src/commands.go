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
		if ok && err == nil {
			return bulkString(value)
		}

		if errors.Is(err, ErrWrongType) {
			return errorReply(ErrorWrongType, err.Error())
		}

		return nullBulk()
	case "RPUSH":
		if len(cmd.args) < 2 {
			return errWrongArgs(cmd.name)
		}

		key := cmd.args[0]
		values := cmd.args[1:]

		n, err := store.RPush(key, values...)
		if err == nil {
			return integer(n)
		}

		return errorReply(Error, err.Error())
	case "LPUSH":
		if len(cmd.args) < 2 {
			return errWrongArgs(cmd.name)
		}

		key := cmd.args[0]
		values := cmd.args[1:]

		n, err := store.LPush(key, values...)
		if err == nil {
			return integer(n)
		}

		return errorFor(err)
	case "LRANGE":
		if len(cmd.args) != 3 {
			return errWrongArgs(cmd.name)
		}

		key := cmd.args[0]
		start, err := strconv.Atoi(cmd.args[1])
		if err != nil {
			return errorReply(Error, fmt.Sprintf("invalid start '%s'", cmd.args[1]))
		}

		end, err := strconv.Atoi(cmd.args[2])
		if err != nil {
			return errorReply(Error, fmt.Sprintf("invalid end '%s'", cmd.args[2]))
		}

		list, err := store.LRange(key, start, end)
		if err == nil {
			return array(list)
		}

		return errorFor(err)
	case "LLEN":
		if len(cmd.args) != 1 {
			return errWrongArgs(cmd.name)
		}

		key := cmd.args[0]

		n, err := store.LLen(key)
		if err != nil {
			integer(n)
		}

		return errorFor(err)
	default:
		return errorReply(Error, fmt.Sprintf("unknown command '%s'", cmd.name))
	}
}

func errorFor(err error) string {
	if errors.Is(err, ErrWrongType) {
		return errorReply(ErrorWrongType, "Operation against a key holding the wrong kind of value")
	}

	return errorReply(Error, err.Error())
}

func errWrongArgs(name string) string {
	return errorReply(Error, fmt.Sprintf("wrong number of arguments for '%s' command", name))
}
