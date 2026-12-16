// Package omptest builds omp session fixtures for tests. Production code
// never imports it.
package omptest

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"testing/fstest"
	"time"
)

// timeValue matches the two ways omp writes a time, whatever the key: an ISO
// 8601 string in UTC with milliseconds (submatch 1), or epoch milliseconds as
// an object value: a whole number of exactly 13 digits (submatch 2). File
// paths such as parentSession write their dates with dashes, so they don't
// match.
var timeValue = regexp.MustCompile(`"(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z)"|:(\d{13})[,}\]\s]`)

const isoMillis = "2006-01-02T15:04:05.000Z"

// ShiftedSessions copies the session files in src and moves every time in
// their .jsonl files by the same amount, so that the latest time becomes
// newest (to the millisecond). The gaps between times stay as written, so a
// fixture with fixed dates can be placed relative to the clock a test runs at.
//
// Each time keeps its format and length, so the padding omp writes on title
// lines stays valid. Other files and all file names are copied unchanged.
func ShiftedSessions(src fs.FS, newest time.Time) (fstest.MapFS, error) {
	files := fstest.MapFS{}
	var latest time.Time
	err := fs.WalkDir(src, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(src, name)
		if err != nil {
			return err
		}
		files[name] = &fstest.MapFile{Data: data}
		if path.Ext(name) != ".jsonl" {
			return nil
		}
		for _, match := range timeValue.FindAllSubmatchIndex(data, -1) {
			t, _, err := parseTime(data, match)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if t.After(latest) {
				latest = t
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if latest.IsZero() {
		return nil, errors.New("omptest: no times to shift")
	}

	// Times are written to the millisecond and formatting drops the rest, so
	// any part of newest finer than that disappears.
	offset := newest.Sub(latest)
	for name, file := range files {
		if path.Ext(name) != ".jsonl" {
			continue
		}
		shifted, err := shiftTimes(file.Data, offset)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		file.Data = shifted
	}
	return files, nil
}

// shiftTimes returns a copy of data with every time moved by offset.
func shiftTimes(data []byte, offset time.Duration) ([]byte, error) {
	shifted := make([]byte, 0, len(data))
	end := 0
	for _, match := range timeValue.FindAllSubmatchIndex(data, -1) {
		t, epoch, err := parseTime(data, match)
		if err != nil {
			return nil, err
		}
		t = t.Add(offset)

		valueStart, valueEnd := match[2], match[3]
		value := t.Format(isoMillis)
		if epoch {
			valueStart, valueEnd = match[4], match[5]
			value = strconv.FormatInt(t.UnixMilli(), 10)
		}
		shifted = append(shifted, data[end:valueStart]...)
		shifted = append(shifted, value...)
		end = valueEnd
	}
	return append(shifted, data[end:]...), nil
}

// parseTime reads the time in one timeValue match; epoch reports whether it
// was written as epoch milliseconds.
func parseTime(data []byte, match []int) (t time.Time, epoch bool, err error) {
	if match[2] >= 0 {
		t, err = time.Parse(isoMillis, string(data[match[2]:match[3]]))
		return t, false, err
	}
	millis, err := strconv.ParseInt(string(data[match[4]:match[5]]), 10, 64)
	return time.UnixMilli(millis).UTC(), true, err
}
