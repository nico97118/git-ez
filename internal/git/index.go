// SPDX-License-Identifier: GPL-3.0-only
package git

import (
	"bytes"
	"iter"
	"strconv"
	"strings"

	"github.com/nico97118/git-ez-go/internal/failure"
)

type IndexEntry struct {
	Path string
	Stage
	Number int
	Tag    byte
}

// IndexEntries decodes ls-files --stage -z, optionally tagged by -v.
// Preserve raw path bytes, including tabs. Callers decide which stages,
// modes and filename encodings are admissible for their operation.
func IndexEntries(raw []byte) iter.Seq2[IndexEntry, error] {
	return func(yield func(IndexEntry, error) bool) {
		for entry := range bytes.SplitSeq(raw, []byte{0}) {
			if len(entry) == 0 {
				continue
			}
			header, path, ok := bytes.Cut(entry, []byte{'\t'})
			var tag byte
			if len(header) > 1 && header[1] == ' ' {
				tag = header[0]
				header = header[2:]
			}
			fields := strings.Fields(string(header))
			if !ok || len(path) == 0 || len(fields) != 3 {
				yield(IndexEntry{}, failure.New(failure.Execution, "Malformed Git index entry"))
				return
			}
			stage, err := strconv.Atoi(fields[2])
			if err != nil || stage < 0 || stage > 3 {
				yield(IndexEntry{}, failure.New(failure.Execution, "Invalid Git index stage"))
				return
			}
			if !yield(IndexEntry{Path: string(path), Stage: Stage{Mode: fields[0], OID: fields[1]}, Number: stage, Tag: tag}, nil) {
				return
			}
		}
	}
}
