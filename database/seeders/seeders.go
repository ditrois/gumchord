package seeders

import (
	"app/actions"
	"context"
	_ "embed"
	"encoding/json"
	laravel "go.laravel.com"
)

//go:embed demo.json
var demo []byte
var All = []laravel.Seeder{{Name: "demo", Run: seedDemo}}

func seedDemo(ctx context.Context) error {
	var songs []actions.SongInput
	if err := json.Unmarshal(demo, &songs); err != nil {
		return err
	}
	return actions.ImportSongs(ctx, songs)
}
