package models

type Report struct {
	ID                                              int64
	Category, Name, Email, PageURL, Message, Status string
	Revision                                        int
	CreatedAt, UpdatedAt                            string
}

func (r Report) CategoryLabel() string {
	switch r.Category {
	case "request":
		return "Request chord"
	case "correction":
		return "Koreksi chord / lirik"
	case "copyright":
		return "Hak cipta"
	default:
		return "Pertanyaan umum"
	}
}
func (r Report) StatusLabel() string {
	switch r.Status {
	case "resolved":
		return "Selesai"
	case "spam":
		return "Spam"
	default:
		return "Baru"
	}
}
