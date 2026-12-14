// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only

package audit

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestValidateArchiveRejectsTraversalAndDuplicateEntries(t *testing.T) {
	for _, names := range [][]string{{"../outside"}, {"/absolute"}, {"folder\\outside"}, {"report.json", "report.json"}, {"a", "a/b"}, {"a/b", "a"}, {"../run.json"}, {"folder/./file"}} {
		var data bytes.Buffer
		writer := zip.NewWriter(&data)
		for _, name := range names {
			file, err := writer.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Write([]byte("sample")); err != nil {
				t.Fatal(err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		reader, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
		if err != nil {
			if strings.Contains(err.Error(), "insecure file path") {
				continue
			}
			t.Fatal(err)
		}
		if _, err := validateArchive(context.Background(), reader); err == nil {
			t.Fatalf("accepted unsafe entries %q", names)
		}
	}
}
