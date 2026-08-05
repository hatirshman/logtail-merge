package tailer

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeLog(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func TestParseLineRFC3339(t *testing.T) {
	entry, err := ParseLine("a.log", "2024-05-01T10:00:01Z disk almost full\n")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if entry.Text != "disk almost full" {
		t.Errorf("text = %q", entry.Text)
	}
	if entry.Source != "a.log" {
		t.Errorf("source = %q", entry.Source)
	}
	if got := entry.Time.UTC().Format(time.RFC3339); got != "2024-05-01T10:00:01Z" {
		t.Errorf("time = %q", got)
	}
}

func TestParseLineSpaceSeparator(t *testing.T) {
	entry, err := ParseLine("b.log", "2024-05-01 10:00:01 worker restarted\n")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if entry.Text != "worker restarted" {
		t.Errorf("text = %q", entry.Text)
	}
}

func TestParseLineWithoutStamp(t *testing.T) {
	entry, err := ParseLine("c.log", "starting up\n")
	if err != ErrNoTimestamp {
		t.Fatalf("err = %v, want ErrNoTimestamp", err)
	}
	if entry.Text != "starting up" {
		t.Errorf("text = %q", entry.Text)
	}
}

func TestRunMergesSources(t *testing.T) {
	dir := t.TempDir()
	first := writeLog(t, dir, "a.log", "2024-05-01T10:00:02Z second a\n2024-05-01T10:00:04Z fourth a\n")
	second := writeLog(t, dir, "b.log", "2024-05-01T10:00:01Z first b\n2024-05-01T10:00:03Z third b\n")

	var out bytes.Buffer
	merger := New([]string{first, second}, Options{}, &out)
	if err := merger.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("got %d lines: %v", len(lines), lines)
	}
	want := []string{"first b", "second a", "third b", "fourth a"}
	for i, suffix := range want {
		if !strings.HasSuffix(lines[i], suffix) {
			t.Errorf("line %d = %q, want suffix %q", i, lines[i], suffix)
		}
	}
}

func TestRunCountsSkippedLines(t *testing.T) {
	dir := t.TempDir()
	path := writeLog(t, dir, "c.log", "2024-05-01T10:00:01Z kept\nno stamp here\n")

	var out bytes.Buffer
	merger := New([]string{path}, Options{}, &out)
	if err := merger.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	stats := merger.Stats()
	if stats.Lines != 1 {
		t.Errorf("lines = %d, want 1", stats.Lines)
	}
	if stats.Skipped != 1 {
		t.Errorf("skipped = %d, want 1", stats.Skipped)
	}
}

func TestFollowStopsOnContextCancel(t *testing.T) {
	dir := t.TempDir()
	path := writeLog(t, dir, "a.log", "2024-05-01T10:00:01Z hello\n")

	var out bytes.Buffer
	merger := New([]string{path}, Options{Follow: true, FromStart: true, PollInterval: 5 * time.Millisecond}, &out)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	if err := merger.Run(ctx); err == nil {
		t.Fatal("expected the follow loop to stop with a context error")
	}
	if !strings.Contains(out.String(), "hello") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestStatusHandlerServesStats(t *testing.T) {
	var out bytes.Buffer
	merger := New([]string{"a.log", "b.log"}, Options{}, &out)
	server := httptest.NewServer(StatusHandler(merger))
	defer server.Close()

	resp, err := http.Get(server.URL + "/stats")
	if err != nil {
		t.Fatalf("get stats: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var stats Stats
	if err := json.NewDecoder(resp.Body).Decode(&stats); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if stats.Sources != 2 {
		t.Errorf("sources = %d, want 2", stats.Sources)
	}
}
