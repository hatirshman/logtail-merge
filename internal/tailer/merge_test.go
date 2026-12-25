package tailer

import (
	"testing"
	"time"
)

func TestMergeKeepsInsertionOrderForEqualStamps(t *testing.T) {
	stamp := time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)
	entries := []Entry{
		{Time: stamp, Source: "a.log", Text: "first"},
		{Time: stamp, Source: "b.log", Text: "second"},
		{Time: stamp, Source: "c.log", Text: "third"},
	}
	merged := Merge(entries)
	for i, want := range []string{"first", "second", "third"} {
		if merged[i].Text != want {
			t.Fatalf("index %d = %q, want %q", i, merged[i].Text, want)
		}
	}
}

func TestMergeSortsAcrossSources(t *testing.T) {
	early := time.Date(2024, 5, 1, 9, 59, 59, 0, time.UTC)
	late := time.Date(2024, 5, 1, 10, 0, 1, 0, time.UTC)
	merged := Merge([]Entry{
		{Time: late, Source: "a.log", Text: "late"},
		{Time: early, Source: "b.log", Text: "early"},
	})
	if merged[0].Text != "early" || merged[1].Text != "late" {
		t.Fatalf("unexpected order: %v", merged)
	}
}

func TestMergeLeavesInputAlone(t *testing.T) {
	entries := []Entry{
		{Time: time.Date(2024, 5, 1, 10, 0, 2, 0, time.UTC), Text: "later"},
		{Time: time.Date(2024, 5, 1, 10, 0, 1, 0, time.UTC), Text: "earlier"},
	}
	_ = Merge(entries)
	if entries[0].Text != "later" {
		t.Fatalf("Merge mutated its argument: %v", entries)
	}
}
