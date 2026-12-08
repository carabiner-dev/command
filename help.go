// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package command

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Tier says how often a flag is needed, which decides whether the help
// of a command shows it.
//
// Options sets add up: a command that takes a few of them ends up with
// dozens of flags, most of which most people never set. The help shows
// the common flags and says how many it left out; --help-all shows
// them all. A flag left out of the help works the same as any other,
// and completes in the shell.
type Tier int

const (
	// TierDefault is the tier of a flag that names none: the tier of
	// its set, which is common when the set names none either.
	TierDefault Tier = iota

	// TierCommon is a flag most invocations need. The help shows it.
	TierCommon

	// TierAdvanced is a flag few invocations need. The help leaves it
	// out unless all the flags, or those of its group, are asked for.
	TierAdvanced
)

const (
	// annotationTier marks a flag as advanced. A flag without it is
	// common.
	annotationTier = "carabiner.dev/flag-tier"

	// annotationGroup names the group of a flag.
	annotationGroup = "carabiner.dev/flag-group"

	// annotationMore carries, on a command, the note about the flags
	// its help left out, while the help is rendered.
	annotationMore = "carabiner.dev/help-more"

	tierAdvanced = "advanced"

	helpFlagName    = "help"
	helpAllFlagName = "help-all"

	// helpAllEverything is the value of --help-all given with no
	// group. It is not the name of a group.
	helpAllEverything = "all"
)

// moreFlagsTemplate ends the usage of a command with the note about the
// flags left out, when there is one.
const moreFlagsTemplate = `{{with index .Annotations "` + annotationMore + `"}}
{{.}}
{{end}}`

// tier returns the tier of the flag with the id: its own, or the one of
// the set, or common.
func (c *OptionsSetConfig) tier(id string) Tier {
	return cmp.Or(c.Flags[id].Tier, c.Tier, TierCommon)
}

// group returns the name of the group of the flags of the set.
func (c *OptionsSetConfig) group() string {
	return cmp.Or(c.Group, c.FlagPrefix)
}

// MarkFlags records on the flags of the set, as registered on the
// command, their tier and their group, for the help to read. An options
// set calls it at the end of its AddFlags:
//
//	func (o *Options) AddFlags(cmd *cobra.Command) {
//		cmd.PersistentFlags().StringVar(&o.Path, o.Config().LongFlag("path"), ...)
//		o.Config().MarkFlags(cmd)
//	}
//
// Flags of the config that are not registered on the command are passed
// over: a set need not register them all.
func (c *OptionsSetConfig) MarkFlags(cmd *cobra.Command) {
	for id := range c.Flags {
		flag := lookupFlag(cmd, c.LongFlag(id))
		if flag == nil {
			continue
		}
		setFlagTier(flag, c.tier(id))
		if group := c.group(); group != "" {
			annotate(flag, annotationGroup, group)
		}
	}
}

// Promote makes flags of the command common, whatever the options set
// that registered them says. The application has the last word on what
// its help shows: an options set cannot know which of its flags matter
// most to the command that takes it.
func Promote(cmd *cobra.Command, names ...string) error {
	return retier(cmd, TierCommon, names)
}

// Demote makes flags of the command advanced, leaving them out of its
// short help. See Promote.
func Demote(cmd *cobra.Command, names ...string) error {
	return retier(cmd, TierAdvanced, names)
}

func retier(cmd *cobra.Command, tier Tier, names []string) error {
	for _, name := range names {
		flag := lookupFlag(cmd, name)
		if flag == nil {
			return fmt.Errorf("command %q has no flag %q", cmd.Name(), name)
		}
		setFlagTier(flag, tier)
	}
	return nil
}

// lookupFlag finds a flag of the command by its long name, among those
// it defines and those its parents hand down.
func lookupFlag(cmd *cobra.Command, name string) *pflag.Flag {
	if name == "" {
		return nil
	}
	for _, flags := range []*pflag.FlagSet{cmd.PersistentFlags(), cmd.Flags(), cmd.InheritedFlags()} {
		if flag := flags.Lookup(name); flag != nil {
			return flag
		}
	}
	return nil
}

func setFlagTier(flag *pflag.Flag, tier Tier) {
	if tier == TierAdvanced {
		annotate(flag, annotationTier, tierAdvanced)
		return
	}
	delete(flag.Annotations, annotationTier)
}

func annotate(flag *pflag.Flag, key, value string) {
	if flag.Annotations == nil {
		flag.Annotations = map[string][]string{}
	}
	flag.Annotations[key] = []string{value}
}

func isAdvanced(flag *pflag.Flag) bool {
	return slices.Contains(flag.Annotations[annotationTier], tierAdvanced)
}

func flagGroup(flag *pflag.Flag) string {
	if groups := flag.Annotations[annotationGroup]; len(groups) > 0 {
		return groups[0]
	}
	return ""
}

// helpRequest is what the help flags of an invocation ask for. The two
// flags share it: --help-all is --help with more to show.
type helpRequest struct {
	help bool
	// all is the group to show whole, helpAllEverything for every
	// flag, or empty for the short help.
	all string
}

// helpFlag is the --help flag. It stands in for the one cobra defines,
// which is a plain bool: this one also reads true when --help-all is
// given, so that either makes cobra print the help.
type helpFlag struct{ req *helpRequest }

func (f *helpFlag) String() string   { return strconv.FormatBool(f.req.help) }
func (f *helpFlag) Type() string     { return "bool" }
func (f *helpFlag) IsBoolFlag() bool { return true }

func (f *helpFlag) Set(value string) error {
	help, err := strconv.ParseBool(value)
	if err != nil {
		return err
	}
	f.req.help = help
	return nil
}

// helpAllFlag is the --help-all flag: alone it asks for every flag, and
// with a value for the flags of one group.
type helpAllFlag struct{ req *helpRequest }

func (f *helpAllFlag) String() string { return f.req.all }
func (f *helpAllFlag) Type() string   { return "group" }

func (f *helpAllFlag) Set(value string) error {
	f.req.all = cmp.Or(strings.TrimSpace(value), helpAllEverything)
	f.req.help = true
	return nil
}

// InstallTieredHelp makes the help of the command and of every command
// under it show the common flags only, and adds the --help-all flag
// that shows the rest: all of them, or with --help-all=<group> those of
// one group next to the common ones. A help that leaves flags out ends
// with a note that says how many, of which groups, and how to see them.
//
// The usage printed with an error is the short one too.
//
// Call it once, on the root command, before it executes. Flags are
// common unless an options set marked them (OptionsSetConfig.MarkFlags)
// or the application did (Demote), so installing it changes nothing
// until some are.
func InstallTieredHelp(root *cobra.Command) {
	req := &helpRequest{}

	// cobra defines --help itself unless the command already has one,
	// and asks it for a bool. Defining both here, on the same request,
	// is what lets --help-all print the help.
	flags := root.PersistentFlags()
	flags.VarPF(&helpFlag{req: req}, helpFlagName, "h", "show the help of the command").NoOptDefVal = "true"
	flags.VarPF(
		&helpAllFlag{req: req}, helpAllFlagName, "",
		"show the help with every flag, or with those of one group (--"+helpAllFlagName+"=<group>)",
	).NoOptDefVal = helpAllEverything

	// The default usage function renders the usage template. Flags are
	// left out of it by hiding them while it runs.
	render := root.UsageFunc()
	root.SetUsageTemplate(root.UsageTemplate() + moreFlagsTemplate)
	root.SetUsageFunc(func(cmd *cobra.Command) error {
		restore := hideAdvanced(cmd, req.all)
		defer restore()
		return render(cmd)
	})
}

// hideAdvanced hides the advanced flags of the command that were not
// asked for, and sets the note about them on the command. The function
// it returns puts everything back.
func hideAdvanced(cmd *cobra.Command, shown string) (restore func()) {
	var hidden []*pflag.Flag
	groups := map[string]int{}
	visit := func(flag *pflag.Flag) {
		if flag.Hidden || !isAdvanced(flag) || slices.Contains(hidden, flag) {
			return
		}
		group := flagGroup(flag)
		if shown == helpAllEverything || (shown != "" && shown == group) {
			return
		}
		flag.Hidden = true
		hidden = append(hidden, flag)
		groups[group]++
	}
	cmd.LocalFlags().VisitAll(visit)
	cmd.InheritedFlags().VisitAll(visit)

	previous, had := cmd.Annotations[annotationMore]
	if len(hidden) > 0 {
		if cmd.Annotations == nil {
			cmd.Annotations = map[string]string{}
		}
		cmd.Annotations[annotationMore] = moreFlagsNote(len(hidden), groups)
	}

	return func() {
		for _, flag := range hidden {
			flag.Hidden = false
		}
		if len(hidden) == 0 {
			return
		}
		if had {
			cmd.Annotations[annotationMore] = previous
			return
		}
		delete(cmd.Annotations, annotationMore)
	}
}

// moreFlagsNote says how many flags the help left out, of which groups,
// and how to see them.
func moreFlagsNote(total int, groups map[string]int) string {
	names := make([]string, 0, len(groups))
	for name := range groups {
		if name != "" {
			names = append(names, name)
		}
	}
	slices.Sort(names)

	var b strings.Builder
	if total == 1 {
		b.WriteString("1 more flag not shown")
	} else {
		fmt.Fprintf(&b, "%d more flags not shown", total)
	}
	if len(names) > 0 {
		parts := make([]string, 0, len(names)+1)
		for _, name := range names {
			parts = append(parts, fmt.Sprintf("%s (%d)", name, groups[name]))
		}
		if others := groups[""]; others > 0 {
			parts = append(parts, fmt.Sprintf("other (%d)", others))
		}
		b.WriteString(": " + strings.Join(parts, ", "))
	}
	b.WriteString(".\nUse --" + helpAllFlagName + " to see them")
	if len(names) > 0 {
		b.WriteString(", or --" + helpAllFlagName + "=<group> for those of one group")
	}
	b.WriteString(".")
	return b.String()
}
