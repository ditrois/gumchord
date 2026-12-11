package actions

import (
	"encoding/json"
	"testing"
)

func TestChordRepositoryIdentityAcceptsOnlyThePrivateCurrentOrPlannedName(t *testing.T) {
	for _, name := range []string{"gumchord", "gumchord-private"} {
		valid := map[string]any{"id": 1485844407, "name": name, "full_name": "ditrois/" + name, "private": true, "archived": false, "owner": map[string]string{"login": "ditrois"}}
		data, err := json.Marshal(valid)
		if err != nil {
			t.Fatal(err)
		}
		var repo chordRepository
		if err := json.Unmarshal(data, &repo); err != nil || !repo.valid() {
			t.Fatalf("valid private identity rejected: %s, %v", name, err)
		}
		for _, change := range []map[string]any{
			{"id": 1489463633, "private": false}, {"id": "1485844407"}, {"id": 1},
			{"private": false}, {"private": nil}, {"archived": true}, {"archived": nil},
			{"owner": map[string]string{"login": "other"}}, {"owner": nil},
			{"name": "gumchord-code", "full_name": "ditrois/gumchord-code"},
			{"full_name": "other/" + name},
		} {
			candidate := map[string]any{}
			for key, value := range valid {
				candidate[key] = value
			}
			for key, value := range change {
				candidate[key] = value
			}
			encoded, err := json.Marshal(candidate)
			if err != nil {
				t.Fatal(err)
			}
			var invalid chordRepository
			if json.Unmarshal(encoded, &invalid) == nil && invalid.valid() {
				t.Fatalf("unsafe repository identity accepted: %v", change)
			}
		}
	}
}
