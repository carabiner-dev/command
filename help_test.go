// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package command

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const (
	toolName     = "tool"
	flagRoots    = "roots"
	flagInstance = "instance"
	flagClient   = "client"
)

// testSet is an options set with a common flag and two advanced ones.
type testSet struct {
	config *OptionsSetConfig
	prefix string
	values [3]string
}

func (s *testSet) Config() *OptionsSetConfig {
	if s.config == nil {
		s.config = &OptionsSetConfig{
			FlagPrefix: s.prefix,
			Flags: map[string]FlagConfig{
				flagRoots:    {Long: flagRoots, Help: "roots file"},
				flagInstance: {Long: flagInstance, Help: "instance to use", Tier: TierAdvanced},
				flagClient:   {Long: flagClient, Help: "client id", Tier: TierAdvanced},
				"unused":     {Long: "unused", Help: "never registered", Tier: TierAdvanced},
			},
		}
	}
	return s.config
}

func (s *testSet) AddFlags(cmd *cobra.Command) {
	cfg := s.Config()
	for i, id := range []string{flagRoots, flagInstance, flagClient} {
		cmd.PersistentFlags().StringVar(&s.values[i], cfg.LongFlag(id), "", cfg.HelpText(id))
	}
	cfg.MarkFlags(cmd)
}

func (s *testSet) Validate() error { return nil }

var _ OptionsSet = (*testSet)(nil)

// newTestRoot returns a root command with a runnable subcommand that
// takes two options sets and a flag of its own.
func newTestRoot(t *testing.T) (root, verify *cobra.Command, ran *bool) {
	t.Helper()
	ran = new(bool)
	root = &cobra.Command{Use: toolName, SilenceErrors: true}
	verify = &cobra.Command{
		Use:   "verify",
		Short: "verify things",
		Args:  cobra.NoArgs,
		RunE:  func(*cobra.Command, []string) error { *ran = true; return nil },
	}
	verify.Flags().Bool("strict", false, "be strict")
	(&testSet{prefix: "sigstore"}).AddFlags(verify)
	(&testSet{prefix: "spiffe"}).AddFlags(verify)
	root.AddCommand(verify)
	return root, verify, ran
}

func run(t *testing.T, root *cobra.Command, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

func requireContains(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in:\n%s", want, out)
		}
	}
}

func requireMissing(t *testing.T, out string, unwanted ...string) {
	t.Helper()
	for _, s := range unwanted {
		if strings.Contains(out, s) {
			t.Fatalf("did not expect %q in:\n%s", s, out)
		}
	}
}

const moreNote = "4 more flags not shown: sigstore (2), spiffe (2).\n" +
	"Use --help-all to see them, or --help-all=<group> for those of one group."

func TestTieredHelpShort(t *testing.T) {
	for _, arg := range []string{"--help", "-h"} {
		root, _, ran := newTestRoot(t)
		InstallTieredHelp(root)
		out, err := run(t, root, "verify", arg)
		if err != nil {
			t.Fatal(err)
		}
		if *ran {
			t.Fatal("the command ran")
		}
		requireContains(t, out,
			"verify things", "--strict", "--sigstore-roots", "--spiffe-roots", "--help-all", moreNote,
		)
		requireMissing(t, out, "--sigstore-instance", "--sigstore-client", "--spiffe-instance", "--spiffe-client")
	}
}

func TestTieredHelpAll(t *testing.T) {
	root, _, ran := newTestRoot(t)
	InstallTieredHelp(root)
	out, err := run(t, root, "verify", "--help-all")
	if err != nil {
		t.Fatal(err)
	}
	if *ran {
		t.Fatal("the command ran")
	}
	requireContains(t, out,
		"--strict", "--sigstore-roots", "--sigstore-instance", "--sigstore-client",
		"--spiffe-roots", "--spiffe-instance", "--spiffe-client",
	)
	requireMissing(t, out, "more flag")
}

func TestTieredHelpOneGroup(t *testing.T) {
	root, _, _ := newTestRoot(t)
	InstallTieredHelp(root)
	out, err := run(t, root, "verify", "--help-all=spiffe")
	if err != nil {
		t.Fatal(err)
	}
	requireContains(t, out,
		"--strict", "--sigstore-roots", "--spiffe-roots", "--spiffe-instance", "--spiffe-client",
		"2 more flags not shown: sigstore (2).",
	)
	requireMissing(t, out, "--sigstore-instance", "--sigstore-client")

	// A group nobody has shows nothing more.
	root, _, _ = newTestRoot(t)
	InstallTieredHelp(root)
	out, err = run(t, root, "verify", "--help-all=nope")
	if err != nil {
		t.Fatal(err)
	}
	requireContains(t, out, moreNote)
}

// A flag left out of the help works as any other, and the help of one
// run says nothing about the next.
func TestTieredHelpLeavesFlagsWorking(t *testing.T) {
	root, verify, ran := newTestRoot(t)
	InstallTieredHelp(root)

	if _, err := run(t, root, "verify", "--help"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sigstore-instance", "spiffe-client"} {
		if verify.Flag(name).Hidden {
			t.Fatalf("--%s was left hidden after the help", name)
		}
	}
	if _, ok := verify.Annotations[annotationMore]; ok {
		t.Fatal("the note was left on the command")
	}

	out, err := run(t, root, "verify", "--sigstore-instance", "github", "--help=false")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !*ran {
		t.Fatal("the command did not run")
	}
	if got := verify.Flag("sigstore-instance").Value.String(); got != "github" {
		t.Fatalf("flag value is %q", got)
	}
}

// The usage that goes with an error is the short one.
func TestTieredHelpUsageOnError(t *testing.T) {
	root, _, ran := newTestRoot(t)
	InstallTieredHelp(root)
	out, err := run(t, root, "verify", "--nope")
	if err == nil {
		t.Fatal("expected an error")
	}
	if *ran {
		t.Fatal("the command ran")
	}
	requireContains(t, out, "--sigstore-roots", moreNote)
	requireMissing(t, out, "--sigstore-instance")
}

// The root, which has none of the flags, has nothing left out.
func TestTieredHelpNothingLeftOut(t *testing.T) {
	root, _, _ := newTestRoot(t)
	InstallTieredHelp(root)
	out, err := run(t, root, "--help")
	if err != nil {
		t.Fatal(err)
	}
	requireContains(t, out, "verify", "--help-all")
	requireMissing(t, out, "more flag")

	// With no flag marked, the help is the whole help.
	plain := &cobra.Command{Use: toolName, Run: func(*cobra.Command, []string) {}}
	plain.Flags().String("one", "", "first")
	plain.Flags().String("two", "", "second")
	InstallTieredHelp(plain)
	out, err = run(t, plain, "--help")
	if err != nil {
		t.Fatal(err)
	}
	requireContains(t, out, "--one", "--two")
	requireMissing(t, out, "more flag")
}

// The application has the last word on what its help shows.
func TestPromoteDemote(t *testing.T) {
	root, verify, _ := newTestRoot(t)
	InstallTieredHelp(root)
	if err := Promote(verify, "sigstore-instance"); err != nil {
		t.Fatal(err)
	}
	if err := Demote(verify, "strict", "spiffe-roots"); err != nil {
		t.Fatal(err)
	}
	if err := Demote(verify, "nope"); err == nil {
		t.Fatal("expected an error for a flag that is not there")
	}

	out, err := run(t, root, "verify", "--help")
	if err != nil {
		t.Fatal(err)
	}
	requireContains(t, out,
		"--sigstore-instance", "--sigstore-roots",
		"5 more flags not shown: sigstore (1), spiffe (3), other (1).",
	)
	requireMissing(t, out, "--strict", "--spiffe-roots", "--sigstore-client")
}

// A set can make its flags advanced as a whole, and a flag can still
// say it is common. The group is the prefix unless the set names one.
func TestSetTierAndGroup(t *testing.T) {
	t.Parallel()
	cfg := &OptionsSetConfig{
		FlagPrefix: "oidc",
		Group:      "login",
		Tier:       TierAdvanced,
		Flags: map[string]FlagConfig{
			"token":    {Long: "token", Tier: TierCommon},
			flagClient: {Long: flagClient},
		},
	}
	cmd := &cobra.Command{Use: toolName}
	cmd.Flags().String(cfg.LongFlag("token"), "", "")
	cmd.Flags().String(cfg.LongFlag(flagClient), "", "")
	cfg.MarkFlags(cmd)

	if isAdvanced(cmd.Flag("oidc-token")) {
		t.Fatal("the flag that says it is common is advanced")
	}
	if !isAdvanced(cmd.Flag("oidc-client")) {
		t.Fatal("the flag of an advanced set is common")
	}
	for _, name := range []string{"oidc-token", "oidc-client"} {
		if got := flagGroup(cmd.Flag(name)); got != "login" {
			t.Fatalf("group of --%s is %q", name, got)
		}
	}
}

func TestMoreFlagsNote(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		total  int
		groups map[string]int
		want   string
	}{
		{1, map[string]int{"": 1}, "1 more flag not shown.\nUse --help-all to see them."},
		{3, map[string]int{"": 3}, "3 more flags not shown.\nUse --help-all to see them."},
		{
			3,
			map[string]int{"pki": 1, "sigstore": 2},
			"3 more flags not shown: pki (1), sigstore (2).\n" +
				"Use --help-all to see them, or --help-all=<group> for those of one group.",
		},
	} {
		if got := moreFlagsNote(tc.total, tc.groups); got != tc.want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, tc.want)
		}
	}
}
