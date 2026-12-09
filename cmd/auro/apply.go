package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/Type-B-Digital/auro/internal/buildinfo"
	"github.com/Type-B-Digital/auro/internal/policy/repo"
	"github.com/Type-B-Digital/auro/internal/registry"
	"github.com/Type-B-Digital/auro/packs"
)

// applyFlags are `auro apply`'s flags.
type applyFlags struct{ ref, repo, by string }

func applyCommand(getenv func(string) string, code *int) *cobra.Command {
	var f applyFlags
	cmd := &cobra.Command{
		Use:   "apply --ref <ref> --repo <name> [--by person:<key>] [dir]",
		Short: "Write one commit of a policy repo's rules and policies to the registry",
		Long: `Write the rules and policies of a client policy repo, as one commit holds them,
to the registry at DATABASE_URL, with Auro's defaults built in. It refuses
whatever the Authorizer's build would refuse, before it writes.

--by names the registered person applying it. It may be left out only while the
registry holds no registered person, and then the apply records no one.

Exit 0 when applied, 1 when refused or failed, and 2 on a usage, configuration
or database error.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			*code = apply(cmd.Context(), dir, f, getenv("DATABASE_URL"), buildinfo.Version, cmd.OutOrStdout(), cmd.ErrOrStderr())
			return nil
		},
	}
	cmd.Flags().StringVar(&f.ref, "ref", "", "a branch, tag or commit in the Git checkout that holds dir")
	cmd.Flags().StringVar(&f.repo, "repo", "", "the repository's name as config names it, such as northwind/policy")
	cmd.Flags().StringVar(&f.by, "by", "", "person:<key>, the registered person applying it")
	_ = cmd.MarkFlagRequired("ref")
	_ = cmd.MarkFlagRequired("repo")
	return cmd
}

// apply is `auro apply` (AURO-44, design.md, decision 1). It reads the repo at
// dir as the commit f.ref holds it, and writes it to the registry at
// databaseURL through registry.Apply. It returns the exit code.
func apply(ctx context.Context, dir string, f applyFlags, databaseURL, version string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		_, _ = fmt.Fprintln(stderr, "auro apply:", err)
		return code
	}
	key, err := personKey(f.by)
	if err != nil {
		return fail(2, err)
	}
	if databaseURL == "" {
		return fail(2, errors.New("DATABASE_URL is not set"))
	}
	c, err := readCommit(ctx, dir, f.ref)
	if err != nil {
		return fail(2, err)
	}
	defer func() { _ = c.Close() }()
	// A refused repo still gets its row, failed with the refusal.
	r, refusal := repo.Repo{}, c.Refusal
	if refusal == nil {
		var warnings []string
		r, warnings, refusal = repo.Load(packs.Repo, c.FS)
		for _, w := range warnings {
			_, _ = fmt.Fprintln(stderr, "auro apply: warning:", w)
		}
	}

	// The pool connects only when it's first used, so this error is the URL's.
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fail(2, errDatabaseURL)
	}
	defer pool.Close()
	in := registry.ApplyInput{
		Repo: r, Refusal: refusal, Ref: f.ref, CommitSHA: c.SHA, RepoName: f.repo, Version: version,
		Waiting: func(running uuid.NullUUID) {
			if running.Valid {
				_, _ = fmt.Fprintf(stderr, "auro apply: apply %s is running, so this one waits for it\n", running.UUID)
				return
			}
			_, _ = fmt.Fprintln(stderr, "auro apply: another apply is starting, so this one waits for it")
		},
	}
	if key != "" {
		id, err := registry.RegisteredPerson(ctx, pool, key)
		if err != nil {
			return fail(2, fmt.Errorf("--by: %w", err))
		}
		in.AppliedBy = uuid.NullUUID{UUID: id, Valid: true}
	}

	sum, err := registry.Apply(ctx, pool, in)
	switch {
	case errors.Is(err, registry.ErrAppliedBy):
		return fail(2, fmt.Errorf("--by: %w", err))
	case err != nil && sum.ID == uuid.Nil: // before its row: the database, not the repo
		return fail(2, err)
	case err != nil:
		return fail(1, fmt.Errorf("apply %s failed: %w", sum.ID, err))
	}
	_, _ = fmt.Fprintf(stdout, "applied %s at %s as apply %s\n", f.repo, c.SHA, sum.ID)
	_, _ = fmt.Fprintf(stdout, "rules:    %d added, %d changed, %d retired\n", sum.Rules.Added, sum.Rules.Changed, sum.Rules.Retired)
	_, _ = fmt.Fprintf(stdout, "policies: %d added, %d changed, %d retired\n", sum.Policies.Added, sum.Policies.Changed, sum.Policies.Retired)
	if !in.AppliedBy.Valid {
		_, _ = fmt.Fprintln(stdout, "no one was recorded as applying it, because the registry holds no registered person")
	}
	if w := versionWarning(sum.PreviousVersion, version); w != "" {
		_, _ = fmt.Fprintln(stderr, "auro apply: warning:", w)
	}
	return 0
}

// personKey is the key in --by person:<key>, and "" when --by is left out.
func personKey(by string) (string, error) {
	if by == "" {
		return "", nil
	}
	if key, ok := strings.CutPrefix(by, "person:"); ok && key != "" {
		return key, nil
	}
	// A person's key comes from their name, so it isn't repeated (ADR-022).
	return "", errors.New("--by isn't person:<key>")
}

// versionWarning is the warning when the latest applied apply before this one
// recorded another auro_version, or none, and "" otherwise. Apply writes the
// Auro defaults built into the binary that runs it, so they may differ (Thahsan,
// #531).
func versionWarning(previous *string, version string) string {
	switch {
	case previous == nil || *previous == version:
		return ""
	case *previous == "":
		return fmt.Sprintf("the last apply recorded no auro version, and this is auro %s, whose Auro defaults may differ", version)
	default:
		return fmt.Sprintf("the last apply was by auro %s, and this is auro %s, whose Auro defaults may differ", *previous, version)
	}
}
