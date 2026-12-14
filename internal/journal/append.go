// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package journal

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/nico97118/git-ez-go/internal/failure"
)

// AppendLog owns one lazily created evidence file. Its owner serializes records
// and captures for that file. A failed write permanently stops further appends.
type AppendLog struct {
	journal   *Journal
	name      string
	file      *os.File
	size      int64
	err       error
	published bool
	messages  Messages
}

func (j *Journal) AppendLog(name string) *AppendLog {
	return &AppendLog{journal: j, name: name}
}

func (l *AppendLog) check() error {
	if err := l.journal.Check(); err != nil {
		return err
	}
	actual, err := l.journal.root.Lstat(l.name)
	if err != nil {
		return err
	}
	held, err := l.file.Stat()
	if err != nil {
		return err
	}
	if !actual.Mode().IsRegular() || !os.SameFile(actual, held) || held.Size() != l.size {
		return errors.New("Append log was replaced or resized")
	}
	return nil
}

func (l *AppendLog) write(p []byte) (int, error) {
	if l.err != nil || len(p) == 0 {
		return 0, l.err
	}
	if l.file == nil {
		if filepath.Base(l.name) != l.name || l.name == "." || l.name == ".." {
			l.err = errors.New("Invalid append log name")
			return 0, l.err
		}
		if l.err = l.journal.Check(); l.err != nil {
			return 0, l.err
		}
		l.file, l.err = l.journal.root.OpenFile(l.name, os.O_APPEND|os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
		if l.err != nil {
			return 0, l.err
		}
	}
	n, err := l.file.Write(p)
	l.size += int64(n)
	l.err = err
	return n, err
}

func (l *AppendLog) sync() error {
	if l.err != nil || l.file == nil {
		return l.err
	}
	l.err = l.check()
	if l.err == nil {
		l.err = l.file.Sync()
	}
	if l.err == nil && !l.published {
		dir, err := l.journal.root.Open(".")
		if err == nil {
			err = errors.Join(dir.Sync(), dir.Close())
		}
		l.err = err
		l.published = err == nil
	}
	return l.err
}

func (l *AppendLog) Close() error {
	if l.file == nil {
		return nil
	}
	return l.file.Close()
}

func (l *AppendLog) JSON(value any) (StreamRange, error) {
	if l.err != nil {
		return StreamRange{}, failure.Wrap(failure.Audit, "Cannot append JSON audit record", l.err)
	}
	offset := l.size
	data, err := FilterJSON(value, l.journal.secrets...)
	if err == nil && l.name == "events.jsonl" {
		data, err = l.messages.transform(data, false)
	}
	if err == nil && l.file != nil {
		err = l.check()
	}
	if err == nil {
		_, err = l.write(append(data, '\n'))
	}
	if err == nil {
		err = l.sync()
	}
	if err != nil {
		l.err = err
		return StreamRange{}, failure.Wrap(failure.Audit, "Cannot append JSON audit record", err)
	}
	return StreamRange{File: l.name, Offset: offset, Length: l.size - offset}, nil
}

// StreamRange identifies a complete filtered byte range within a session file.
type StreamRange struct {
	File   string `json:"file"`
	Offset int64  `json:"offset"`
	Length int64  `json:"length"`
}

// AppendCapture filters each command independently so no redaction state is
// carried from one command's stream into the next.
type AppendCapture struct {
	mu     sync.Mutex
	log    *AppendLog
	filter io.WriteCloser
	offset int64
	closed bool
	err    error
}

type appendWriter struct{ log *AppendLog }

func (w appendWriter) Write(p []byte) (int, error) { return w.log.write(p) }

func (l *AppendLog) Capture() *AppendCapture {
	c := &AppendCapture{log: l, offset: l.size}
	if l.file != nil && l.err == nil {
		l.err = l.check()
	}
	c.filter = l.journal.FilterWriter(appendWriter{l})
	return c
}

func (c *AppendCapture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return 0, os.ErrClosed
	}
	return c.filter.Write(p)
}

func (c *AppendCapture) Finish() (StreamRange, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		if err := c.filter.Close(); err != nil {
			c.log.err = err
		}
		if err := c.log.sync(); err != nil {
			c.err = failure.Wrap(failure.Audit, "Cannot append command output", err)
		}
	}
	return StreamRange{File: c.log.name, Offset: c.offset, Length: c.log.size - c.offset}, c.err
}
