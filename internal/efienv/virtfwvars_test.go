// This file is part of nullboot
// Copyright 2026 Canonical Ltd.
// SPDX-License-Identifier: GPL-3.0-only

package efienv_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	efi "github.com/canonical/go-efilib"
	check "gopkg.in/check.v1"

	"github.com/canonical/nullboot/internal/efienv"
)

type virtFwVarsSuite struct{}

var _ = check.Suite(&virtFwVarsSuite{})

type testVirtFwVar struct {
	Name string `json:"name"`
	GUID string `json:"guid"`
	Attr uint32 `json:"attr"`
	Data string `json:"data"`
}

type testVirtFwVarsStore struct {
	Version   int             `json:"version"`
	Variables []testVirtFwVar `json:"variables"`
}

func makeTestVirtFwVars(c *check.C) []testVirtFwVar {
	specs := []struct {
		name string
		guid efi.GUID
	}{
		{"PK", efi.GlobalVariable},
		{"KEK", efi.GlobalVariable},
		{"db", efi.ImageSecurityDatabaseGuid},
		{"dbx", efi.ImageSecurityDatabaseGuid},
	}

	var vars []testVirtFwVar
	for _, s := range specs {
		raw, err := os.ReadFile(filepath.Join("testdata", s.name))
		c.Assert(err, check.IsNil)
		vars = append(vars, testVirtFwVar{
			Name: s.name,
			GUID: s.guid.String(),
			Attr: 39,
			Data: hex.EncodeToString(raw),
		})
	}
	return vars
}

func marshalStore(c *check.C, store testVirtFwVarsStore) *bytes.Reader {
	b, err := json.Marshal(store)
	c.Assert(err, check.IsNil)
	return bytes.NewReader(b)
}

func (s *virtFwVarsSuite) TestNewConfigFromVirtFwVarsMatchesExpectedUEFIConfig(c *check.C) {
	vars := makeTestVirtFwVars(c)
	// Add an unrelated variable and a decoy with a matching name but wrong GUID.
	vars = append(vars,
		testVirtFwVar{
			Name: "BootOrder",
			GUID: efi.GlobalVariable.String(),
			Attr: 7,
			Data: "00000100",
		},
		testVirtFwVar{
			Name: "PK",
			GUID: efi.ImageSecurityDatabaseGuid.String(),
			Attr: 39,
			Data: "deadbeef",
		},
		testVirtFwVar{
			Name: "db",
			GUID: efi.GlobalVariable.String(),
			Attr: 39,
			Data: "cafebabe",
		},
	)

	cfg, err := efienv.NewConfigFromVirtFwVars(marshalStore(c, testVirtFwVarsStore{
		Version:   2,
		Variables: vars,
	}))
	c.Assert(err, check.IsNil)

	expectedJSON, err := os.ReadFile("testdata/uefi.json")
	c.Assert(err, check.IsNil)

	var expected efienv.Config
	c.Assert(json.Unmarshal(expectedJSON, &expected), check.IsNil)

	c.Check(cfg, check.DeepEquals, &expected)
}

func (s *virtFwVarsSuite) TestNewConfigFromVirtFwVarsMissingVariable(c *check.C) {
	allVars := makeTestVirtFwVars(c)

	for i, dropped := range allVars {
		subset := make([]testVirtFwVar, 0, len(allVars)-1)
		subset = append(subset, allVars[:i]...)
		subset = append(subset, allVars[i+1:]...)

		_, err := efienv.NewConfigFromVirtFwVars(marshalStore(c, testVirtFwVarsStore{
			Version:   2,
			Variables: subset,
		}))
		c.Check(err, check.ErrorMatches, `missing required UEFI variable `+dropped.Name+` \(.*\)`)
	}
}

func (s *virtFwVarsSuite) TestNewConfigFromVirtFwVarsWrongGUIDCountsAsMissing(c *check.C) {
	vars := makeTestVirtFwVars(c)
	// Change PK's GUID to the wrong one.
	vars[0].GUID = efi.ImageSecurityDatabaseGuid.String()

	_, err := efienv.NewConfigFromVirtFwVars(marshalStore(c, testVirtFwVarsStore{
		Version:   2,
		Variables: vars,
	}))
	c.Check(err, check.ErrorMatches, `missing required UEFI variable PK \(.*\)`)
}

func (s *virtFwVarsSuite) TestNewConfigFromVirtFwVarsUnsupportedVersion(c *check.C) {
	vars := makeTestVirtFwVars(c)

	for _, version := range []int{0, 1} {
		_, err := efienv.NewConfigFromVirtFwVars(marshalStore(c, testVirtFwVarsStore{
			Version:   version,
			Variables: vars,
		}))
		c.Check(err, check.ErrorMatches, `unsupported virt-fw-vars JSON version .* \(expected 2\)`)
	}
}

func (s *virtFwVarsSuite) TestNewConfigFromVirtFwVarsInvalidHex(c *check.C) {
	vars := makeTestVirtFwVars(c)
	vars[2].Data = "not-valid-hex"

	_, err := efienv.NewConfigFromVirtFwVars(marshalStore(c, testVirtFwVarsStore{
		Version:   2,
		Variables: vars,
	}))
	c.Check(err, check.ErrorMatches, `cannot decode hex data for variable db: .*`)
}

func (s *virtFwVarsSuite) TestNewConfigFromVirtFwVarsInvalidGUID(c *check.C) {
	vars := makeTestVirtFwVars(c)
	vars[1].GUID = "not-a-guid"

	_, err := efienv.NewConfigFromVirtFwVars(marshalStore(c, testVirtFwVarsStore{
		Version:   2,
		Variables: vars,
	}))
	c.Check(err, check.ErrorMatches, `cannot decode GUID "not-a-guid" for variable KEK: .*`)
}

func (s *virtFwVarsSuite) TestNewConfigFromVirtFwVarsDuplicateVariable(c *check.C) {
	vars := makeTestVirtFwVars(c)
	vars = append(vars, vars[0])

	_, err := efienv.NewConfigFromVirtFwVars(marshalStore(c, testVirtFwVarsStore{
		Version:   2,
		Variables: vars,
	}))
	c.Check(err, check.ErrorMatches, `duplicate UEFI variable PK \(.*\)`)
}

func (s *virtFwVarsSuite) TestNewConfigFromVirtFwVarsMalformedJSON(c *check.C) {
	_, err := efienv.NewConfigFromVirtFwVars(strings.NewReader("{invalid"))
	c.Check(err, check.ErrorMatches, `cannot decode virt-fw-vars JSON: .*`)
}
