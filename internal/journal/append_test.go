// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package journal_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/nico97118/git-ez-go/internal/journal"
)

func TestAppendedStreamsRetainFilteredByteRanges(t *testing.T) {
	j, err := journal.Session(t.TempDir(), "sample-secret")
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	log := j.AppendLog("stdout")
	defer log.Close()

	empty, err := log.Capture().Finish()
	path := filepath.Join(j.Directory, "stdout")
	if _, statErr := os.Stat(path); err != nil || empty.Length != 0 || !os.IsNotExist(statErr) {
		t.Fatal(empty, err, statErr)
	}
	first := log.Capture()
	for _, chunk := range []string{"before sample-", "secret\x00\xff"} {
		if _, err := io.WriteString(first, chunk); err != nil {
			t.Fatal(err)
		}
	}
	one, err := first.Finish()
	want := []byte("before <redacted>\x00\xff")
	if err != nil || one.Offset != 0 || one.Length != int64(len(want)) {
		t.Fatal(one, err)
	}
	second := log.Capture()
	if _, err := io.WriteString(second, "second"); err != nil {
		t.Fatal(err)
	}
	two, err := second.Finish()
	if err != nil || two.Offset != one.Length || two.Length != 6 {
		t.Fatal(two, err)
	}
	out, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(out, append(want, "second"...)) {
		t.Fatalf("Unexpected bytes %q: %v", out, err)
	}
}

func TestAppendLogRefusesWritesAfterReplacement(t *testing.T) {
	j, err := journal.Session(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	log := j.AppendLog("events.jsonl")
	defer log.Close()
	if _, err := log.JSON(1); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(j.Directory, "events.jsonl")
	moved := path + ".saved"
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, path); err != nil {
		t.Fatal(err)
	}
	if _, err := log.JSON(2); err == nil {
		t.Fatal("Followed a replacement symlink")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(moved, path); err != nil {
		t.Fatal(err)
	}
	if _, err := log.JSON(3); err == nil {
		t.Fatal("Continued appending after failure")
	}
	out, err := os.ReadFile(path)
	if err != nil || string(out) != "1\n" {
		t.Fatalf("Published prefix changed: %q, %v", out, err)
	}
}
