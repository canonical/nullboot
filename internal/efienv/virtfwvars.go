// This file is part of nullboot
// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: GPL-3.0-only

package efienv

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"

	efi "github.com/canonical/go-efilib"
)

// virtFwVarsSupportedVersion is the value of the "version" field in the JSON
// produced by `virt-fw-vars --output-json`.
const virtFwVarsSupportedVersion = 2

// virtFwVar is one variable record in the JSON produced by
// `virt-fw-vars --output-json`.
type virtFwVar struct {
	Name string `json:"name"`
	GUID string `json:"guid"`
	Attr uint32 `json:"attr"`
	Data string `json:"data"`
	Time string `json:"time,omitempty"`
}

// virtFwVarsStore is the top-level variable store JSON produced by
// `virt-fw-vars --output-json`.
type virtFwVarsStore struct {
	Version   int         `json:"version"`
	Variables []virtFwVar `json:"variables"`
}

// NewConfigFromVirtFwVars parses a JSON variable store produced by
// `virt-fw-vars --output-json` (format version 2) and extracts PK, KEK, db,
// and dbx into a Config.
func NewConfigFromVirtFwVars(r io.Reader) (*Config, error) {
	var store virtFwVarsStore
	dec := json.NewDecoder(r)
	if err := dec.Decode(&store); err != nil {
		return nil, fmt.Errorf("cannot decode virt-fw-vars JSON: %w", err)
	}

	if store.Version != virtFwVarsSupportedVersion {
		return nil, fmt.Errorf("unsupported virt-fw-vars JSON version %d (expected %d)", store.Version, virtFwVarsSupportedVersion)
	}

	var config Config
	targets := []struct {
		name string
		guid efi.GUID
		dest *[]byte
		seen bool
	}{
		{name: "PK", guid: efi.GlobalVariable, dest: &config.PK},
		{name: "KEK", guid: efi.GlobalVariable, dest: &config.KEK},
		{name: "db", guid: efi.ImageSecurityDatabaseGuid, dest: &config.Db},
		{name: "dbx", guid: efi.ImageSecurityDatabaseGuid, dest: &config.Dbx},
	}

	for _, v := range store.Variables {
		for i := range targets {
			if v.Name != targets[i].name {
				continue
			}

			guid, err := efi.DecodeGUIDString(v.GUID)
			if err != nil {
				return nil, fmt.Errorf("cannot decode GUID %q for variable %s: %w", v.GUID, v.Name, err)
			}
			if guid != targets[i].guid {
				break
			}

			if targets[i].seen {
				return nil, fmt.Errorf("duplicate UEFI variable %s (%s)", v.Name, guid)
			}

			data, err := hex.DecodeString(v.Data)
			if err != nil {
				return nil, fmt.Errorf("cannot decode hex data for variable %s: %w", v.Name, err)
			}

			*targets[i].dest = data
			targets[i].seen = true
			break
		}
	}

	for _, t := range targets {
		if !t.seen {
			return nil, fmt.Errorf("missing required UEFI variable %s (%s)", t.name, t.guid)
		}
	}

	return &config, nil
}
