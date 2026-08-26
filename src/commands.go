package main

import (
	"errors"
	"fmt"
	"log"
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
		if err != nil {
			return errorFor(err)
		}
		if !ok {
			return nullBulk()
		}

		return bulkString(value)
	case "RPUSH":
		if len(cmd.args) < 2 {
			return errWrongArgs(cmd.name)
		}

		key := cmd.args[0]
		values := cmd.args[1:]

		n, err := store.RPush(key, values...)
		if err != nil {
			return errorFor(err)
		}

		return integer(n)
	case "LPUSH":
		if len(cmd.args) < 2 {
			return errWrongArgs(cmd.name)
		}

		key := cmd.args[0]
		values := cmd.args[1:]

		n, err := store.LPush(key, values...)
		if err != nil {
			return errorFor(err)
		}

		return integer(n)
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
		if err != nil {
			return errorFor(err)
		}

		return array(list)
	case "LLEN":
		if len(cmd.args) != 1 {
			return errWrongArgs(cmd.name)
		}

		key := cmd.args[0]

		n, err := store.LLen(key)
		if err != nil {
			return errorFor(err)
		}

		return integer(n)
	case "LPOP":
		if len(cmd.args) != 1 && len(cmd.args) != 2 {
			return errWrongArgs(cmd.name)
		}

		key := cmd.args[0]
		count := 1
		if len(cmd.args) == 2 {
			var err error
			count, err = strconv.Atoi((cmd.args[1]))
			if err != nil || count < 0 {
				return errorReply(Error, fmt.Sprintf("value out of range, must be positive '%s'", cmd.args[1]))
			}
		}

		list, ok, err := store.LPop(key, count)
		if err != nil {
			return errorFor(err)
		}
		if len(cmd.args) == 1 {
			if !ok {
				return nullBulk()
			}

			return bulkString(list[0])
		}
		if !ok {
			return nullArray()
		}

		return array(list)
	case "BLPOP":
		if len(cmd.args) < 2 {
			return errWrongArgs(cmd.name)
		}

		keys := cmd.args[:len(cmd.args)-1]
		timeout, err := strconv.Atoi(cmd.args[len(cmd.args)-1])
		if err != nil || timeout < 0 {
			return errorReply(Error, fmt.Sprintf("value out of range, must be positive '%s'", cmd.args[1]))
		}

		var ttl time.Duration
		ttl = time.Duration(timeout) * time.Second

		result, errChan := store.BLPop(ttl, keys...)

		select {
		case res := <-result:
			log.Println(res)
			if len(res) == 0 {
				return nullArray()
			}

			return array(res)
		case er := <-errChan:
			log.Println(er)
			return errorFor(er)
		}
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
