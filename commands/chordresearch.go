package commands

import (
	"app/actions"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"io"
	"os"
)

type SurveyChordResearch struct {
	bucket        string
	offset, limit int
}

func (*SurveyChordResearch) Name() string { return "chord-references:survey" }
func (*SurveyChordResearch) Description() string {
	return "List private research candidates by views without fetching or saving charts"
}
func (cmd *SurveyChordResearch) Flags(f *flag.FlagSet) {
	f.StringVar(&cmd.bucket, "bucket", "", "text_candidate, other_links or no_reference")
	f.IntVar(&cmd.offset, "offset", 0, "Skip this many candidates within the selected bucket")
	f.IntVar(&cmd.limit, "limit", 50, "Return 1–200 candidates in addition to full counts")
}
func (cmd *SurveyChordResearch) Run(ctx context.Context, c *console.Console) error {
	survey, err := actions.SurveyChordResearch(ctx, cmd.bucket, cmd.offset, cmd.limit)
	if err != nil {
		return err
	}
	b, err := json.Marshal(survey)
	if err != nil {
		return err
	}
	c.Line(string(b))
	return nil
}

type StageChordResearch struct {
	apply              bool
	digest, permission string
}

func (*StageChordResearch) Name() string { return "chord-references:stage" }
func (*StageChordResearch) Description() string {
	return "Preview or stage an exact reviewed batch into private raw-chord Drafts"
}

func (*StageChordResearch) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "FILE", Description: "Private JSON array of reviewed charts", Required: true}}
}

func (cmd *StageChordResearch) Flags(f *flag.FlagSet) {
	f.BoolVar(&cmd.apply, "apply", false, "Save only if the entire manifest passes current checks")
	f.StringVar(&cmd.digest, "sha256", "", "Exact manifest SHA-256 returned by preview; required for apply")
	f.StringVar(&cmd.permission, "permission-note", "", "Private owner-authorized source scope; required for apply")
}

func (cmd *StageChordResearch) Run(ctx context.Context, c *console.Console) error {
	f, err := os.Open(c.Args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	const maxManifest = 16 << 20
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > maxManifest {
		return fmt.Errorf("expected a regular private manifest file no larger than 16 MiB")
	}
	content, err := io.ReadAll(io.LimitReader(f, maxManifest+1))
	if err != nil {
		return err
	}
	if len(content) > maxManifest {
		return fmt.Errorf("manifest exceeds 16 MiB")
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(content))
	if cmd.apply && cmd.digest != digest {
		return fmt.Errorf("manifest SHA-256 differs from the approved dry run")
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	var entries []actions.ResearchChord
	if err := decoder.Decode(&entries); err != nil {
		return fmt.Errorf("invalid reviewed chord manifest; no data written")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return fmt.Errorf("expected a single JSON array")
	}
	results, err := actions.StageResearchChords(ctx, entries, cmd.permission, cmd.apply)
	if err != nil {
		return err
	}
	var saved, held int
	for _, result := range results {
		if result.Status == "saved" {
			saved++
		} else if result.Status == "held" {
			held++
		}
	}
	report, err := json.Marshal(struct {
		SHA256  string                        `json:"sha256"`
		Applied bool                          `json:"applied"`
		Saved   int                           `json:"saved"`
		Held    int                           `json:"held"`
		Results []actions.ResearchChordResult `json:"results"`
	}{digest, cmd.apply && held == 0, saved, held, results})
	if err != nil {
		return err
	}
	c.Line(string(report))
	if cmd.apply && held != 0 {
		return fmt.Errorf("%d held entries; nothing was written", held)
	}
	return nil
}
