package commands

import (
	"app/actions"
	"context"
	"encoding/json"
	"fmt"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"io"
	"os"
)

type ImportCatalogue struct{}

func (*ImportCatalogue) Name() string        { return "catalogue:import" }
func (*ImportCatalogue) Description() string { return "Import or update songs from a local JSON file" }
func (*ImportCatalogue) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "FILE", Description: "JSON array of songs", Required: true}}
}
func (*ImportCatalogue) Run(ctx context.Context, c *console.Console) error {
	f, err := os.Open(c.Args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() > 4<<20 {
		return fmt.Errorf("import exceeds 4 MiB")
	}
	decoder := json.NewDecoder(io.LimitReader(f, 4<<20))
	decoder.DisallowUnknownFields()
	var songs []actions.SongInput
	if err = decoder.Decode(&songs); err != nil {
		return err
	}
	var extra any
	if err = decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("expected a single JSON array")
	}
	if err = actions.ImportSongs(ctx, songs); err != nil {
		return err
	}
	c.Successf("Imported %d songs.", len(songs))
	return nil
}
