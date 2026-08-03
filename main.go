package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hatirshman/logtail-merge/internal/tailer"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "logtail:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("logtail", flag.ContinueOnError)
	follow := flags.Bool("follow", false, "keep files open and poll for new lines")
	fromStart := flags.Bool("from-start", false, "with -follow, read existing lines first")
	interval := flags.Duration("interval", 250*time.Millisecond, "poll interval used by -follow")
	statusAddr := flags.String("status-addr", "", "host:port for the JSON status endpoint")
	if err := flags.Parse(args); err != nil {
		return err
	}
	paths := flags.Args()
	if len(paths) == 0 {
		return errors.New("usage: logtail [flags] file [file...]")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	opts := tailer.Options{Follow: *follow, FromStart: *fromStart, PollInterval: *interval}
	merger := tailer.New(paths, opts, os.Stdout)

	if *statusAddr != "" {
		server := &http.Server{
			Addr:              *statusAddr,
			Handler:           tailer.StatusHandler(merger),
			ReadHeaderTimeout: 5 * time.Second,
		}
		go func() {
			<-ctx.Done()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = server.Shutdown(shutdownCtx)
		}()
		go func() {
			if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				fmt.Fprintln(os.Stderr, "logtail: status server:", err)
			}
		}()
	}

	if err := merger.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}
