package commands

import (
	"app/actions"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"strings"
	"time"
)

type FetchChordReferences struct {
	apply      bool
	limit      int
	permission string
}

func (*FetchChordReferences) Name() string { return "chord-references:fetch" }
func (*FetchChordReferences) Description() string {
	return "Preview eligible source IDs; --apply imports authorized raw material, never Ready or published"
}
func (c *FetchChordReferences) Flags(f *flag.FlagSet) {
	f.BoolVar(&c.apply, "apply", false, "Fetch and save each validated source once")
	f.IntVar(&c.limit, "limit", 20, "Maximum records this pass (1–200)")
	f.StringVar(&c.permission, "permission-note", "", "Private owner permission scope; required for --apply")
}
func (cmd *FetchChordReferences) Run(ctx context.Context, c *console.Console) error {
	if cmd.limit < 1 || cmd.limit > 200 {
		return fmt.Errorf("limit must be 1–200")
	}
	if cmd.apply && strings.TrimSpace(cmd.permission) == "" {
		return fmt.Errorf("--permission-note is required; fetching does not establish artist licensing")
	}
	rows, err := actions.ChordImportCandidates(ctx, cmd.limit)
	if err != nil {
		return err
	}
	if !cmd.apply {
		b, _ := json.Marshal(rows)
		c.Line(string(b))
		return nil
	}
	failures := 0
	for i, row := range rows {
		if i > 0 {
			timer := time.NewTimer(time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		id, err := actions.ImportChordReference(ctx, row, cmd.permission)
		if err != nil {
			failures++
			c.Warnf("Song #%d held: %s", row.ID, err)
			continue
		}
		c.Infof("Song #%d: saved private raw receipt #%d; still Draft.", row.ID, id)
	}
	if failures > 0 {
		return fmt.Errorf("%d imports held; successful receipts are preserved, reruns skip saved material", failures)
	}
	return nil
}

type SyncChordTasks struct {
	apply bool
	kind  string
}

func (*SyncChordTasks) Name() string { return "chord-tasks:sync" }
func (*SyncChordTasks) Description() string {
	return "Preview or dispatch guarded Prema intake/Jyo review tasks"
}
func (c *SyncChordTasks) Flags(f *flag.FlagSet) {
	f.BoolVar(&c.apply, "apply", false, "Create only a missing, safely reconciled GitHub issue")
	f.StringVar(&c.kind, "kind", "prema", "prema or jyo")
}
func (cmd *SyncChordTasks) Run(ctx context.Context, c *console.Console) error {
	result, err := actions.SyncChordTask(ctx, cmd.kind, cmd.apply)
	if err == nil {
		c.Line(result)
	}
	return err
}

type ChordContributorAccess struct{ enable, disable bool }

func (*ChordContributorAccess) Name() string { return "chord-contributor:access" }
func (*ChordContributorAccess) Description() string {
	return "Inspect an existing contributor; --enable/--disable changes raw-submission access only"
}
func (*ChordContributorAccess) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "EMAIL", Description: "Verified existing contributor account email", Required: true}}
}
func (c *ChordContributorAccess) Flags(f *flag.FlagSet) {
	f.BoolVar(&c.enable, "enable", false, "Grant only private raw-chord submission access")
	f.BoolVar(&c.disable, "disable", false, "Remove raw-chord submission access without touching admin status")
}
func (cmd *ChordContributorAccess) Run(ctx context.Context, c *console.Console) error {
	if cmd.enable && cmd.disable {
		return fmt.Errorf("choose --enable or --disable")
	}
	u, err := db.SelectOne[struct {
		ID              int64
		CanSubmitChords bool
	}](ctx, "select id,can_submit_chords from users where email=? collate nocase", c.Args[0])
	if err != nil {
		return err
	}
	if cmd.enable || cmd.disable {
		if _, err := db.Exec(ctx, "update users set can_submit_chords=? where id=?", cmd.enable, u.ID); err != nil {
			return err
		}
		u.CanSubmitChords = cmd.enable
	}
	c.Infof("Account #%d raw-chord access: %t; admin permissions unchanged.", u.ID, u.CanSubmitChords)
	return nil
}
