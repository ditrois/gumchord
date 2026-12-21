package commands

import (
	"app/actions"
	"app/services"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"go.laravel.com/console"
)

type PlanPublications struct{ apply, prioritize bool }

func (*PlanPublications) Name() string { return "publication:plan" }
func (*PlanPublications) Description() string {
	return "Preview today's balanced views-first 10–30 Ready schedule; --prioritize refreshes pending choices, --apply saves without publishing"
}
func (cmd *PlanPublications) Flags(f *flag.FlagSet) {
	f.BoolVar(&cmd.apply, "apply", false, "Save today's schedule without publishing songs")
	f.BoolVar(&cmd.prioritize, "prioritize", false, "Prioritize views within each pool's future pending slots without changing times or published history")
}
func (cmd *PlanPublications) Run(ctx context.Context, c *console.Console) error {
	var plan actions.PublicationPlan
	var err error
	if cmd.prioritize {
		plan, err = actions.PrioritizePublicationPlan(ctx, cmd.apply)
	} else {
		plan, err = actions.PublicationPlanForToday(ctx, cmd.apply)
	}
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(plan)
	if err == nil {
		c.Line(string(encoded))
	}
	return err
}

type RunPublications struct{ apply bool }

func (*RunPublications) Name() string { return "publication:tick" }
func (*RunPublications) Description() string {
	return "Preview publishing by default; --apply verifies pages and publishes at most one due song"
}
func (cmd *RunPublications) Flags(f *flag.FlagSet) {
	f.BoolVar(&cmd.apply, "apply", false, "Execute the enabled publishing schedule")
}
func (cmd *RunPublications) Run(ctx context.Context, c *console.Console) error {
	if !cmd.apply {
		return (&PlanPublications{}).Run(ctx, c)
	}
	guarded, release, lockErr := services.From(ctx).Writers.Acquire(ctx)
	if lockErr != nil {
		return lockErr
	}
	defer release()
	ctx = guarded
	if err := actions.VerifyPublication(ctx); err != nil {
		return err
	}
	slot, err := actions.RunPublication(ctx)
	if err != nil {
		return err
	}
	state, err := actions.PublicationState(ctx)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(struct {
		Enabled bool
		Error   string
		Song    *actions.PublicationSlot
	}{state.Enabled, state.LastError, slot})
	if err == nil {
		c.Line(string(encoded))
	}
	return err
}

type PublicationState struct{ enable, pause bool }

func (*PublicationState) Name() string { return "publication:state" }
func (*PublicationState) Description() string {
	return "Show publishing state; --enable or --pause changes the operator setting"
}
func (cmd *PublicationState) Flags(f *flag.FlagSet) {
	f.BoolVar(&cmd.enable, "enable", false, "Enable the approved ongoing schedule")
	f.BoolVar(&cmd.pause, "pause", false, "Pause publishing without losing its history")
}
func (cmd *PublicationState) Run(ctx context.Context, c *console.Console) error {
	if cmd.enable && cmd.pause {
		return fmt.Errorf("choose --enable or --pause")
	}
	if cmd.enable || cmd.pause {
		if err := actions.SetPublicationState(ctx, cmd.enable); err != nil {
			return err
		}
	}
	state, err := actions.PublicationState(ctx)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(state)
	if err == nil {
		c.Line(string(encoded))
	}
	return err
}
