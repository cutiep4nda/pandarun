package sandbox

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// meta is the parsed form of isolate's metadata file.
type meta struct {
	status    string
	message   string
	oomKilled bool
	exitCode  *int
	signal    *int
	cpuMS     *int64
	wallMS    *int64
	memoryKB  *int64
}

func parseMeta(data string) (meta, error) {
	var m meta
	for line := range strings.Lines(data) {
		key, value, ok := strings.Cut(strings.TrimSuffix(line, "\n"), ":")
		if !ok {
			return meta{}, fmt.Errorf("malformed metadata line %q", line)
		}
		var err error
		switch key {
		case "status":
			m.status = value
		case "message":
			m.message = value
		case "cg-oom-killed":
			m.oomKilled = value == "1"
		case "exitcode":
			m.exitCode, err = parseInt(value)
		case "exitsig":
			m.signal, err = parseInt(value)
		case "time":
			m.cpuMS, err = parseMillis(value)
		case "time-wall":
			m.wallMS, err = parseMillis(value)
		case "cg-mem":
			var kb int64
			kb, err = strconv.ParseInt(value, 10, 64)
			m.memoryKB = &kb
		}
		if err != nil {
			return meta{}, fmt.Errorf("metadata %s: %w", key, err)
		}
	}
	return m, nil
}

func parseInt(s string) (*int, error) {
	n, err := strconv.Atoi(s)
	return &n, err
}

func parseMillis(s string) (*int64, error) {
	seconds, err := strconv.ParseFloat(s, 64)
	ms := int64(math.Round(seconds * 1000))
	return &ms, err
}

// outcome maps isolate's status to ours.
func (m meta) outcome() (Status, error) {
	switch {
	case m.status == "XX":
		return "", fmt.Errorf("isolate internal error: %s", m.message)
	case m.oomKilled:
		return StatusMemoryLimit, nil
	case m.status == "TO":
		return StatusTimeLimit, nil
	case m.status == "RE" || m.status == "SG":
		return StatusRuntimeError, nil
	case m.status == "" && m.exitCode != nil:
		return StatusOK, nil
	case m.status == "":
		return "", errors.New("isolate reported no result")
	}
	return "", fmt.Errorf("unknown isolate status %q", m.status)
}
