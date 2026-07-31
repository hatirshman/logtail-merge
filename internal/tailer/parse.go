package tailer

import (
	"errors"
	"sort"
	"strings"
	"time"
)

// Entry is one log line with the timestamp parsed from its prefix.
type Entry struct {
	Time   time.Time
	Source string
	Text   string
	Raw    string
}

// ErrNoTimestamp reports a line that does not start with a known timestamp.
var ErrNoTimestamp = errors.New("tailer: no timestamp prefix")

var layouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
}

// ParseLine splits the leading timestamp from raw and returns the remaining text.
// Lines without a recognisable stamp come back with ErrNoTimestamp so the caller
// can count them instead of dropping them silently.
func ParseLine(source, raw string) (Entry, error) {
	line := strings.TrimLeft(strings.TrimRight(raw, "\r\n"), " \t")
	if stamp, text, ok := splitStamp(line); ok {
		return Entry{Time: stamp, Source: source, Text: text, Raw: line}, nil
	}
	return Entry{Source: source, Text: line, Raw: line}, ErrNoTimestamp
}

func splitStamp(line string) (time.Time, string, bool) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return time.Time{}, "", false
	}
	candidates := []string{fields[0]}
	if len(fields) > 1 {
		candidates = append(candidates, fields[0]+" "+fields[1])
	}
	for _, candidate := range candidates {
		if !strings.HasPrefix(line, candidate) {
			continue
		}
		for _, layout := range layouts {
			stamp, err := time.Parse(layout, candidate)
			if err != nil {
				continue
			}
			return stamp, strings.TrimSpace(line[len(candidate):]), true
		}
	}
	return time.Time{}, "", false
}

// Merge orders entries by timestamp. Entries that share a timestamp keep their
// input order so repeated runs produce the same output.
func Merge(entries []Entry) []Entry {
	merged := make([]Entry, len(entries))
	copy(merged, entries)
	sort.SliceStable(merged, func(i, j int) bool {
		return merged[i].Time.Before(merged[j].Time)
	})
	return merged
}
