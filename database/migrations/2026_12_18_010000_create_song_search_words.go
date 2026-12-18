package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createSongSearchWords(ctx context.Context) error {
	for _, statement := range []string{
		`create virtual table song_search_words using fts5(title, artist_names, aliases,
			tokenize='unicode61 remove_diacritics 2', prefix='2 3 4')`,
		`create virtual table song_search_vocabulary using fts5vocab(song_search_words, 'row')`,
		`create view song_search_word_documents as
			select d.id,d.title,(select group_concat(name,char(31)) from (
				select a.name from song_artist_credits ac join artists a on a.id=ac.artist_id
				where ac.song_id=d.id order by ac.position,a.id)) as artist_names,d.aliases
			from song_search_documents d`,
		`insert into song_search_words(rowid,title,artist_names,aliases)
			select id,title,artist_names,aliases from song_search_word_documents`,
		`create index published_song_chart_title on songs(lower(trim(title))) where status='published'`,
		`create index published_song_search_video on songs(id,youtube_url) where status='published'`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return createSongSearchTriggers(ctx, "song_search_words", "song_search_word_documents")
}
