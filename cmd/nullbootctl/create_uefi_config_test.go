// This file is part of nullboot
// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	efi "github.com/canonical/go-efilib"
)

func writeTestVirtFwVarsFile(t *testing.T, dir string) string {
	t.Helper()

	type virtFwVar struct {
		Name string `json:"name"`
		GUID string `json:"guid"`
		Attr uint32 `json:"attr"`
		Data string `json:"data"`
	}
	type virtFwVarsStore struct {
		Version   int         `json:"version"`
		Variables []virtFwVar `json:"variables"`
	}

	testdataDir := filepath.Join("..", "..", "internal", "efienv", "testdata")
	specs := []struct {
		name string
		guid efi.GUID
	}{
		{"PK", efi.GlobalVariable},
		{"KEK", efi.GlobalVariable},
		{"db", efi.ImageSecurityDatabaseGuid},
		{"dbx", efi.ImageSecurityDatabaseGuid},
	}

	store := virtFwVarsStore{Version: 2}
	for _, s := range specs {
		raw, err := os.ReadFile(filepath.Join(testdataDir, s.name))
		if err != nil {
			t.Fatalf("failed to read testdata %s: %v", s.name, err)
		}
		store.Variables = append(store.Variables, virtFwVar{
			Name: s.name,
			GUID: s.guid.String(),
			Attr: 39,
			Data: hex.EncodeToString(raw),
		})
	}

	data, err := json.Marshal(store)
	if err != nil {
		t.Fatalf("failed to marshal test vars: %v", err)
	}

	inPath := filepath.Join(dir, "vars.json")
	if err := os.WriteFile(inPath, data, 0644); err != nil {
		t.Fatalf("failed to write test vars file: %v", err)
	}
	return inPath
}

func TestCreateUefiConfigExecute(t *testing.T) {
	dir := t.TempDir()
	inPath := writeTestVirtFwVarsFile(t, dir)
	outPath := filepath.Join(dir, "uefi-config.json")

	opts := &createUefiConfigOptions{
		In:  inPath,
		Out: outPath,
	}
	if err := opts.Execute(nil); err != nil {
		t.Fatalf("Execute returned unexpected error: %v", err)
	}

	got, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("failed to read output file: %v", err)
	}

	expected, err := os.ReadFile(filepath.Join("..", "..", "internal", "efienv", "testdata", "uefi.json"))
	if err != nil {
		t.Fatalf("failed to read expected uefi.json: %v", err)
	}

	if !bytes.Equal(got, expected) {
		t.Fatalf("output mismatch:\ngot:\n%s\nexpected:\n%s", got, expected)
	}
}

func TestCreateUefiConfigOverwritesExistingFile(t *testing.T) {
	dir := t.TempDir()
	inPath := writeTestVirtFwVarsFile(t, dir)
	outPath := filepath.Join(dir, "uefi-config.json")

	// Pre-populate with a larger file to verify truncation.
	if err := os.WriteFile(outPath, bytes.Repeat([]byte("X"), 64*1024), 0644); err != nil {
		t.Fatalf("failed to seed existing output file: %v", err)
	}

	opts := &createUefiConfigOptions{
		In:  inPath,
		Out: outPath,
	}
	if err := opts.Execute(nil); err != nil {
		t.Fatalf("Execute returned unexpected error: %v", err)
	}

	got, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("failed to read output file: %v", err)
	}
	expected, err := os.ReadFile(filepath.Join("..", "..", "internal", "efienv", "testdata", "uefi.json"))
	if err != nil {
		t.Fatalf("failed to read expected uefi.json: %v", err)
	}
	if !bytes.Equal(got, expected) {
		t.Fatalf("overwritten output does not match expected uefi.json")
	}
}

func TestCreateUefiConfigErrors(t *testing.T) {
	dir := t.TempDir()
	validIn := writeTestVirtFwVarsFile(t, dir)

	badJSONIn := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badJSONIn, []byte("{bad"), 0644); err != nil {
		t.Fatalf("failed to write bad.json: %v", err)
	}

	tests := []struct {
		name      string
		opts      createUefiConfigOptions
		args      []string
		errSubstr string
		noOutFile bool
	}{
		{
			name: "unexpected positional args",
			opts: createUefiConfigOptions{
				In:  validIn,
				Out: filepath.Join(dir, "unexpected-args.json"),
			},
			args:      []string{"extra"},
			errSubstr: "unexpected arguments",
			noOutFile: true,
		},
		{
			name: "missing input file",
			opts: createUefiConfigOptions{
				In:  filepath.Join(dir, "does-not-exist.json"),
				Out: filepath.Join(dir, "missing-in.json"),
			},
			errSubstr: "cannot open input file",
			noOutFile: true,
		},
		{
			name: "invalid input JSON",
			opts: createUefiConfigOptions{
				In:  badJSONIn,
				Out: filepath.Join(dir, "bad-in.json"),
			},
			errSubstr: "cannot parse virt-fw-vars input",
			noOutFile: true,
		},
		{
			name: "unwritable output path",
			opts: createUefiConfigOptions{
				In:  validIn,
				Out: filepath.Join(dir, "no-such-dir", "out.json"),
			},
			errSubstr: "cannot write output file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.opts.Execute(tt.args)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.errSubstr)
			}
			if !strings.Contains(err.Error(), tt.errSubstr) {
				t.Fatalf("expected error containing %q, got %q", tt.errSubstr, err.Error())
			}
			if tt.noOutFile {
				if _, statErr := os.Stat(tt.opts.Out); !os.IsNotExist(statErr) {
					t.Fatalf("expected output file %s not to be created", tt.opts.Out)
				}
			}
		})
	}
}
