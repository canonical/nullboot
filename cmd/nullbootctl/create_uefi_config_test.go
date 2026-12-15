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

var testVirtFwVarSpecs = []struct {
	name string
	guid efi.GUID
	raw  []byte
}{
	{"PK", efi.GlobalVariable, []byte{0x01, 0x02}},
	{"KEK", efi.GlobalVariable, []byte{0x03, 0x04}},
	{"db", efi.ImageSecurityDatabaseGuid, []byte{0x05, 0x06}},
	{"dbx", efi.ImageSecurityDatabaseGuid, []byte{0x07, 0x08}},
}

// Expected JSON output for testVirtFwVarSpecs. encoding/json
// base64-encodes []byte fields (0x0102 -> "AQI=", and so on).
const expectedTestUEFIConfig = `{
  "PK": "AQI=",
  "KEK": "AwQ=",
  "db": "BQY=",
  "dbx": "Bwg=",
  "omitsReadyToBootEvent": false
}
`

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

	store := virtFwVarsStore{Version: 2}
	for _, s := range testVirtFwVarSpecs {
		store.Variables = append(store.Variables, virtFwVar{
			Name: s.name,
			GUID: s.guid.String(),
			Attr: 39,
			Data: hex.EncodeToString(s.raw),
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

	if string(got) != expectedTestUEFIConfig {
		t.Fatalf("output mismatch:\ngot:\n%s\nexpected:\n%s", got, expectedTestUEFIConfig)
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

	if string(got) != expectedTestUEFIConfig {
		t.Fatalf("overwritten output mismatch:\ngot:\n%s\nexpected:\n%s", got, expectedTestUEFIConfig)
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
