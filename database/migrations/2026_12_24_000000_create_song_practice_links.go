package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createSongPracticeLinks(ctx context.Context) error {
	for _, query := range []string{
		`create table song_practice_links(
			song_id integer not null references songs(id) on delete cascade,
			target_song_id integer not null references songs(id) on delete cascade,
			position integer not null check(position between 1 and 2),
			reason text not null check(length(trim(reason)) between 1 and 160),
			check(song_id<>target_song_id),
			primary key(song_id,position),
			unique(song_id,target_song_id)
		)`,
		"create index song_practice_links_target on song_practice_links(target_song_id)",
	} {
		if _, err := db.Exec(ctx, query); err != nil {
			return err
		}
	}

	pairs := []struct {
		source, target, reason string
		position               int
	}{
		{"mahalini-buru-buru", "bagus-wirata-batur-kintamani", "Coba bentuk C dengan capo 4 pada bagan bernada E, lalu bandingkan dengan bentuk E tanpa capo.", 1},
		{"bagus-wirata-batur-kintamani", "aa-raka-sidan-kuangan-bayuhan", "Lanjutkan latihan capo: ubah bagan F ke bentuk C dengan capo 5 agar nada bunyinya tetap F.", 1},
		{"bagus-wirata-batur-kintamani", "rocktober-firasat", "Bandingkan akhir E–B–E dengan outro Firasat yang menambahkan F setelah putaran F–C–Am–G.", 2},
		{"rocktober-firasat", "dek-ulik-de-kija-kija", "Lanjutkan latihan memberi tanda selesai: penutupnya bergerak C–Em–F–G, lalu berhenti di C.", 1},
	}
	for _, pair := range pairs {
		if _, err := db.Exec(ctx, `insert into song_practice_links(song_id,target_song_id,position,reason)
			select s.id,t.id,?,? from songs s cross join songs t
			where s.slug=? and t.slug=? and s.status='published' and t.status='published'`,
			pair.position, pair.reason, pair.source, pair.target); err != nil {
			return err
		}
	}
	return nil
}
