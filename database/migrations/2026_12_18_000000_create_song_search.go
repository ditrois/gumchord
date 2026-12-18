package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createSongSearch(ctx context.Context) error {
	for _, statement := range []string{
		`create virtual table song_search using fts5(title, artist_names, aliases, tokenize='trigram')`,
		`create view song_search_documents as
			select s.id, s.title,
				(select group_concat(name, ', ') from (
					select a.name from song_artist_credits ac join artists a on a.id=ac.artist_id
					where ac.song_id=s.id order by ac.position,a.id)) as artist_names,
				(select group_concat(nullif(a.aliases, ''), char(31))
				 from song_artist_credits ac join artists a on a.id=ac.artist_id
				 where ac.song_id=s.id) as aliases
			from songs s where s.status='published'`,
		`insert into song_search(rowid,title,artist_names,aliases)
			select id,title,artist_names,aliases from song_search_documents`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return createSongSearchTriggers(ctx, "song_search", "song_search_documents")
}

func createSongSearchTriggers(ctx context.Context, table, documents string) error {
	for _, statement := range []string{
		`create trigger ` + table + `_song_insert after insert on songs
			when new.status='published' begin
				insert into ` + table + `(rowid,title,artist_names,aliases)
					select id,title,artist_names,aliases from ` + documents + ` where id=new.id;
			end`,
		`create trigger ` + table + `_song_update after update of id, title, artist_id, status on songs
			when (old.status='published' or new.status='published')
				and (old.id<>new.id or old.title<>new.title or old.artist_id<>new.artist_id or old.status<>new.status) begin
				` + refreshSongSearch(table, documents, "old.id,new.id") + `
			end`,
		`create trigger ` + table + `_song_delete after delete on songs
			when old.status='published' begin
				delete from ` + table + ` where rowid=old.id;
			end`,
		`create trigger ` + table + `_artist_update after update of name, aliases on artists
			when old.name<>new.name or old.aliases<>new.aliases begin
				` + refreshSongSearch(table, documents, "select id from songs where artist_id=new.id union select song_id from song_collaborators where artist_id=new.id") + `
			end`,
		`create trigger ` + table + `_collaborator_insert after insert on song_collaborators begin
				` + refreshSongSearch(table, documents, "new.song_id") + `
			end`,
		`create trigger ` + table + `_collaborator_update after update of song_id, artist_id, position on song_collaborators
			when old.song_id<>new.song_id or old.artist_id<>new.artist_id or old.position<>new.position begin
				` + refreshSongSearch(table, documents, "old.song_id,new.song_id") + `
			end`,
		`create trigger ` + table + `_collaborator_delete after delete on song_collaborators begin
				` + refreshSongSearch(table, documents, "old.song_id") + `
			end`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

// The ID expressions are fixed trigger SQL. Rebuilding a document runs in the catalog write's transaction.
func refreshSongSearch(table, documents, songIDs string) string {
	return `delete from ` + table + ` where rowid in (` + songIDs + `);
		insert into ` + table + `(rowid,title,artist_names,aliases)
			select id,title,artist_names,aliases from ` + documents + ` where id in (` + songIDs + `);`
}
