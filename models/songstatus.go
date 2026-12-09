package models

const (
	SongDraft     = "draft"
	SongReady     = "ready"
	SongPublished = "published"
)

func ValidSongStatus(status string) bool {
	return status == SongDraft || status == SongReady || status == SongPublished
}
