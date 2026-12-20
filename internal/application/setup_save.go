// SPDX-FileCopyrightText: 2026 git-ez contributors
// SPDX-License-Identifier: GPL-3.0-only
package application

import (
	"bytes"
	"context"
	"crypto/rand"
	"os"
	"reflect"
	"strings"

	"github.com/nico97118/git-ez-go/internal/config"
	"github.com/nico97118/git-ez-go/internal/failure"
	"github.com/nico97118/git-ez-go/internal/git"
)

// Resolve the target without invoking git config --edit, which can create
// a missing file before we have acquired Git's lock.
func setupPath(ctx context.Context, g git.Client, global bool) (string, error) {
	if !global {
		return g.Path(ctx, "config")
	}
	files, err := config.GlobalFiles(g)
	if err != nil {
		return "", err
	}
	for i := len(files) - 1; i >= 0; i-- {
		if _, err := os.Lstat(files[i]); !os.IsNotExist(err) {
			return files[i], nil
		}
	}
	return files[len(files)-1], nil
}

func saveSetup(ctx context.Context, g git.Client, global bool, before, next config.Config, changes []setupChange) error {
	fail := func(message string) error { return failure.New(failure.Configuration, message) }
	path, err := setupPath(ctx, g, global)
	if err != nil {
		return err
	}
	// Stage all changes under Git's lock. Never publish a new server with
	// the previous key, even if a later setting is invalid or Git is interrupted.
	lock := path + ".lock"
	file, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fail("Cannot lock Git configuration. Check for another Git process or a permissions problem.")
	}
	defer func() {
		if lock != "" {
			_ = os.Remove(lock)
		}
	}()
	mode := os.FileMode(0600)
	info, err := os.Lstat(path)
	switch {
	case global && os.IsNotExist(err):
		err = nil // First save starts with an empty, owner-only lock file.
	case err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0200 == 0:
		file.Close()
		return fail("Setup requires a writable, regular Git configuration file.")
	default:
		mode = info.Mode().Perm()
		var data []byte
		data, err = os.ReadFile(path)
		if err == nil {
			_, err = file.Write(data)
		}
	}
	if closeErr := file.Close(); err != nil || closeErr != nil {
		return fail("Cannot stage Git configuration.")
	}

	current, err := config.ReadSetup(ctx, g, global)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(current, before) {
		return fail("Settings changed during setup. Review them and run setup again.")
	}
	if !global {
		r, err := g.Run(ctx, "config", "--show-scope", "--name-only", "--get-regexp", `^ez\.(provider|model|endpoint|apikey|apikeyenv|modelcontexttokens|modelmaxoutputtokens|requestoptions)$`)
		if err != nil || r.ExitCode > 1 {
			return fail("Cannot check Git configuration overrides.")
		}
		for line := range bytes.Lines(r.Stdout) {
			if bytes.HasPrefix(line, []byte("worktree\t")) || bytes.HasPrefix(line, []byte("command\t")) {
				return fail("A worktree or command setting overrides local setup. Check git config --show-scope --name-only --get-regexp '^ez\\.' first.")
			}
		}
	}
	// Never pass a key or arbitrary JSON through argv or Git tracing.
	// Use Git to place each value and reject ambiguous multi-value edits.
	replacements := map[string]string{}
	for _, change := range changes {
		value := change.value
		storingKey := change.name == "ez.apiKey" && value != ""
		if storingKey {
			mode = 0600
		}
		if storingKey || change.name == "ez.requestOptions" {
			value = rand.Text()
			replacements[value] = change.value
		}
		result, err := g.Run(ctx, "config", "--file", lock, change.name, value)
		if err != nil || result.ExitCode != 0 {
			return fail("Cannot update " + change.name + ". Check for multiple values in the selected Git scope.")
		}
	}
	if len(replacements) != 0 {
		raw, err := os.ReadFile(lock)
		if err != nil {
			return fail("Cannot read staged Git settings.")
		}
		// Compact JSON and printable keys contain no literal line breaks.
		escape := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
		for marker, value := range replacements {
			if bytes.Count(raw, []byte(marker)) != 1 {
				return fail("Cannot prepare Git settings.")
			}
			raw = bytes.Replace(raw, []byte(marker), []byte(`"`+escape.Replace(value)+`"`), 1)
		}
		if err := os.WriteFile(lock, raw, 0600); err != nil {
			return fail("Cannot store Git settings.")
		}
	}
	// A later include in the same file can override an otherwise successful
	// write. Check the staged file while its relative includes still resolve.
	for _, change := range changes {
		r, err := g.Run(ctx, "config", "--file", lock, "--includes", "--null", "--get", change.name)
		if err != nil || r.ExitCode != 0 || string(r.Stdout) != change.value+"\x00" {
			return fail("Cannot verify " + change.name + ". Check included Git settings. No changes saved.")
		}
	}
	if err := os.Chmod(lock, mode); err != nil {
		return fail("Cannot set Git configuration permissions.")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(lock, path); err != nil {
		return fail("Cannot save Git configuration.")
	}
	lock = "" // The lock name is available to other Git processes again.
	saved, err := config.ReadSetup(ctx, g, global)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(saved, next) {
		return fail("Saved settings differ from the preview. Check Git overrides before running a probe.")
	}
	return nil
}
