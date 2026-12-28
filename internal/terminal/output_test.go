package terminal

import (
	"bytes"
	"errors"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func write(t *testing.T, shown *output, text string) {
	t.Helper()
	if _, err := shown.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
}

func readNext(t *testing.T, shown *output, watching *viewer, limit int64) string {
	t.Helper()
	data, err := shown.next(t.Context(), watching, limit)
	if err != nil {
		t.Fatal(err)
	}
	shown.confirm(watching, len(data))
	return string(data)
}

func TestOldAndLiveOutputAreSeparated(t *testing.T) {
	shown := newOutput()
	write(t, shown, "before")
	watching, liveFrom := shown.attach()
	write(t, shown, "after")
	if old := readNext(t, shown, watching, liveFrom); old != "before" {
		t.Errorf("old output %q", old)
	}
	if live := readNext(t, shown, watching, math.MaxInt64); live != "after" {
		t.Errorf("live output %q", live)
	}
	shown.close()
	if _, err := shown.next(t.Context(), watching, math.MaxInt64); !errors.Is(err, ErrEnded) {
		t.Errorf("after the end: %v", err)
	}
}

// V-21: endless output keeps only the last part, starting at a whole line.
func TestScrollbackIsBounded(t *testing.T) {
	shown := newOutput()
	line := strings.Repeat("é", 50) + "\n"
	for range 5 * scrollbackBytes / len(line) {
		write(t, shown, line)
	}
	if len(shown.kept) != scrollbackBytes {
		t.Errorf("kept %d bytes", len(shown.kept))
	}
	watching, liveFrom := shown.attach()
	if first := readNext(t, shown, watching, liveFrom); !strings.HasPrefix(first, line) || len(first) > maxChunkBytes {
		t.Errorf("starts with %q, %d bytes", first[:10], len(first))
	}
}

// writeMuch writes 20 blocks and counts the bytes that were accepted.
func writeMuch(shown *output, written *atomic.Int64) {
	block := bytes.Repeat([]byte("x"), 32<<10)
	for range 20 {
		count, err := shown.Write(block)
		if err != nil {
			return
		}
		written.Add(int64(count))
	}
}

// V-21: a connection that does not keep up makes the shell wait.
func TestSlowViewerSlowsShell(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shown := newOutput()
		watching, _ := shown.attach()
		var written atomic.Int64
		go writeMuch(shown, &written)
		time.Sleep(time.Minute)
		if written.Load() > maxUnsentBytes+(32<<10) {
			t.Errorf("wrote %d bytes that nobody received", written.Load())
		}
		shown.detach(watching)
		time.Sleep(time.Minute)
		if written.Load() != 20*32<<10 {
			t.Errorf("wrote %d bytes after detaching", written.Load())
		}
	})
}

// V-08: whoever attaches last is the only viewer.
func TestTakeover(t *testing.T) {
	shown := newOutput()
	first, _ := shown.attach()
	write(t, shown, "text")
	second, _ := shown.attach()
	if _, err := shown.next(t.Context(), first, math.MaxInt64); !errors.Is(err, ErrTakenOver) {
		t.Errorf("first viewer: %v", err)
	}
	shown.detach(first)
	if got := readNext(t, shown, second, math.MaxInt64); got != "text" {
		t.Errorf("second viewer got %q", got)
	}
}
