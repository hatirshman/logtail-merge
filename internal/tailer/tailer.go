package tailer

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
)

// Options controls how files are read and how often follow mode polls.
type Options struct {
	Follow       bool
	FromStart    bool
	PollInterval time.Duration
}

// Stats is the JSON payload served by StatusHandler.
type Stats struct {
	Sources  int   `json:"sources"`
	Lines    int   `json:"lines"`
	Skipped  int   `json:"skipped"`
	Pending  int   `json:"pending"`
	UptimeMS int64 `json:"uptime_ms"`
}

// Tailer merges timestamped lines from several files into one ordered stream.
type Tailer struct {
	paths []string
	opts  Options
	out   io.Writer

	mu      sync.Mutex
	pending []Entry
	lines   int
	skipped int
	started time.Time
}

// New builds a Tailer that writes merged lines to out.
func New(paths []string, opts Options, out io.Writer) *Tailer {
	if opts.PollInterval <= 0 {
		opts.PollInterval = 250 * time.Millisecond
	}
	return &Tailer{paths: paths, opts: opts, out: out, started: time.Now()}
}

type source struct {
	name string
	file *os.File
	buf  *bufio.Reader
}

// Run reads every source once. With Follow enabled it keeps polling until ctx is
// cancelled, which is how the CLI reacts to interrupt and terminate signals.
func (t *Tailer) Run(ctx context.Context) error {
	sources := make([]*source, 0, len(t.paths))
	defer func() {
		for _, src := range sources {
			src.file.Close()
		}
	}()
	for _, path := range t.paths {
		src, err := t.openSource(path)
		if err != nil {
			return err
		}
		sources = append(sources, src)
	}
	for {
		read := 0
		for _, src := range sources {
			n, err := t.drain(src)
			if err != nil {
				return err
			}
			read += n
		}
		if err := t.flush(); err != nil {
			return err
		}
		if !t.opts.Follow {
			return nil
		}
		if read > 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(t.opts.PollInterval):
		}
	}
}

func (t *Tailer) openSource(path string) (*source, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if t.opts.Follow && !t.opts.FromStart {
		if _, err := file.Seek(0, io.SeekEnd); err != nil {
			file.Close()
			return nil, fmt.Errorf("seek %s: %w", path, err)
		}
	}
	return &source{name: path, file: file, buf: bufio.NewReader(file)}, nil
}

// drain reads whole lines until EOF and buffers the parsed entries. A trailing
// line without a newline is parsed once and not read a second time.
func (t *Tailer) drain(src *source) (int, error) {
	count := 0
	for {
		line, err := src.buf.ReadString('\n')
		if len(line) > 0 {
			count++
			entry, parseErr := ParseLine(src.name, line)
			t.mu.Lock()
			if parseErr != nil {
				t.skipped++
			} else {
				t.pending = append(t.pending, entry)
			}
			t.mu.Unlock()
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return count, nil
			}
			return count, fmt.Errorf("read %s: %w", src.name, err)
		}
	}
}

// flush writes buffered entries in timestamp order and bumps the line counter.
func (t *Tailer) flush() error {
	t.mu.Lock()
	batch := t.pending
	t.pending = nil
	t.mu.Unlock()
	for _, entry := range Merge(batch) {
		line := fmt.Sprintf("%s %s %s\n", entry.Time.Format(time.RFC3339), entry.Source, entry.Text)
		if _, err := io.WriteString(t.out, line); err != nil {
			return fmt.Errorf("write: %w", err)
		}
		t.mu.Lock()
		t.lines++
		t.mu.Unlock()
	}
	return nil
}

// Stats returns a snapshot of the counters, safe to call while Run is active.
func (t *Tailer) Stats() Stats {
	t.mu.Lock()
	defer t.mu.Unlock()
	return Stats{
		Sources:  len(t.paths),
		Lines:    t.lines,
		Skipped:  t.skipped,
		Pending:  len(t.pending),
		UptimeMS: time.Since(t.started).Milliseconds(),
	}
}

// StatusHandler serves /healthz and /stats as JSON for external probes.
func StatusHandler(t *Tailer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, `{"status":"ok"}`)
	})
	mux.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(t.Stats())
	})
	return mux
}
