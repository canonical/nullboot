// This file is part of nullboot
// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/canonical/nullboot/internal/efienv"
)

type createUefiConfigOptions struct {
	In  string `short:"i" long:"in" value-name:"<file>" description:"Input JSON file produced by virt-fw-vars --output-json" required:"true"`
	Out string `short:"o" long:"out" value-name:"<file>" description:"Output UEFI config JSON file" required:"true"`
}

func (o *createUefiConfigOptions) Execute(args []string) (err error) {
	if len(args) != 0 {
		return fmt.Errorf("unexpected arguments: %v", args)
	}

	in, err := os.Open(o.In)
	if err != nil {
		return fmt.Errorf("cannot open input file: %w", err)
	}
	defer func() {
		if closeErr := in.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("cannot close input file: %w", closeErr))
		}
	}()

	cfg, err := efienv.NewConfigFromVirtFwVars(in)
	if err != nil {
		return fmt.Errorf("cannot parse virt-fw-vars input: %w", err)
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	// Set indent to match legacy output.
	enc.SetIndent("", "  ")
	if err := enc.Encode(cfg); err != nil {
		return fmt.Errorf("cannot encode UEFI config: %w", err)
	}

	if err := os.WriteFile(o.Out, buf.Bytes(), 0644); err != nil {
		return fmt.Errorf("cannot write output file: %w", err)
	}

	return nil
}
