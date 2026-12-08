// SPDX-FileCopyrightText: Copyright 2025 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package command

import (
	"github.com/spf13/cobra"
)

// OptionsSet is an interface that defines the functions options set need
// to implement to make them reusable.
type OptionsSet interface {
	AddFlags(*cobra.Command)
	Validate() error
	Config() *OptionsSetConfig
}

// OptionsSetConfig configures a flag
type OptionsSetConfig struct {
	FlagPrefix string
	Flags      map[string]FlagConfig

	// Tier is the tier of the flags of the set that do not name their
	// own. The zero value makes them common. See Tier.
	Tier Tier

	// Group names the flags of the set in the help: it is what the
	// note about the flags left out calls them, and what --help-all
	// takes to show them alone. When empty it is the FlagPrefix. Flags
	// with neither belong to no group.
	Group string
}

func (c *OptionsSetConfig) LongFlag(id string) string {
	if _, ok := c.Flags[id]; !ok {
		return ""
	}

	p := ""
	if c.FlagPrefix != "" {
		p = c.FlagPrefix + "-"
	}
	return p + c.Flags[id].Long
}

func (c *OptionsSetConfig) ShortFlag(id string) string {
	if _, ok := c.Flags[id]; !ok {
		return ""
	}

	return c.Flags[id].Short
}

func (c *OptionsSetConfig) HelpText(id string) string {
	if _, ok := c.Flags[id]; !ok {
		return ""
	}

	return c.Flags[id].Help
}

// FlagConfig holds the configuration of a flag
type FlagConfig struct {
	Short string
	Long  string
	Help  string

	// Tier says whether the flag shows in the short help. The zero
	// value follows the tier of the set. See Tier.
	Tier Tier
}
