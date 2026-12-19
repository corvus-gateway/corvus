package history

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"corvus/control/internal/traffic"
)

// ErrNotFound: no request with this id in the day files searched.
var ErrNotFound = errors.New("request not found")

// findSlot lets one request-id search read the day files at a time: a second one waits
// for it (within its own deadline) instead of reading the same files in parallel.
var findSlot = make(chan struct{}, 1)

// FindRequest looks for the request with id rid (32 hex digits, $request_id) in the
// request log files of the day of t and the days before and after it (UTC), newest
// first, and returns the first match. It reads at most those three files and stops when
// ctx ends (the caller sets the time budget): ctx.Err() is returned then.
func (s *Service) FindRequest(ctx context.Context, rid string, t time.Time) (*traffic.Record, error) {
	if !traffic.IsRequestID(rid) {
		return nil, ErrNotFound
	}
	select {
	case findSlot <- struct{}{}:
		defer func() { <-findSlot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	needle := []byte(`"rid":"` + rid + `"`)
	for _, d := range []time.Duration{24 * time.Hour, 0, -24 * time.Hour} {
		day := t.Add(d).UTC().Format("2006-01-02")
		for _, name := range []string{"access-" + day + ".jsonl", "access-" + day + ".jsonl.gz"} {
			r, err := findIn(ctx, filepath.Join(s.logDir(), name), needle)
			if r != nil || (err != nil && !errors.Is(err, os.ErrNotExist)) {
				return r, err
			}
		}
	}
	return nil, ErrNotFound
}

// findIn scans one log file for a line containing needle; nil, nil when there is none.
func findIn(ctx context.Context, path string, needle []byte) (*traffic.Record, error) {
	f, err := OpenLog(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		return nil, nil // unreadable or not gzip data: nothing to find there
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, maxLogLine)
	for n := 0; ; n++ {
		if n%4096 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		line, err := br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			// longer than any record the collector writes: skip the rest of it
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = br.ReadSlice('\n')
			}
			if err == nil {
				continue
			}
		}
		if len(line) > 0 && bytes.Contains(line, needle) {
			var r traffic.Record
			if json.Unmarshal(line, &r) == nil {
				return &r, nil
			}
		}
		if err != nil {
			// end of file, or a truncated .gz (a day still being compressed): what was
			// read is all there is
			return nil, nil
		}
	}
}
