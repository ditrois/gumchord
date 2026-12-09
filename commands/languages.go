package commands

import (
	"app/actions"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"io"
	"os"
)

type BackfillLanguages struct{ apply bool }

func (*BackfillLanguages) Name() string { return "catalogue:languages" }
func (*BackfillLanguages) Description() string {
	return "Dry-run a reviewed language manifest; --apply saves only unchanged unknown languages"
}
func (*BackfillLanguages) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "FILE", Description: "Private JSON language review manifest", Required: true}}
}
func (cmd *BackfillLanguages) Flags(f *flag.FlagSet) {
	f.BoolVar(&cmd.apply, "apply", false, "Apply the reviewed languages instead of a dry run")
}
func (cmd *BackfillLanguages) Run(ctx context.Context, c *console.Console) error {
	f, err := os.Open(c.Args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() > 1<<20 {
		return fmt.Errorf("language manifest exceeds 1 MiB")
	}
	decoder := json.NewDecoder(io.LimitReader(f, 1<<20))
	decoder.DisallowUnknownFields()
	var reviews []actions.LanguageReview
	if err := decoder.Decode(&reviews); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("expected a single JSON array")
	}
	n, err := actions.BackfillLanguages(ctx, reviews, cmd.apply)
	if err != nil {
		return err
	}
	if cmd.apply {
		c.Successf("Updated %d reviewed language fields.", n)
	} else {
		c.Infof("Dry run: %d reviewed language fields would change. No data written.", n)
	}
	return nil
}
