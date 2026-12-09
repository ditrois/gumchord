package models

func Languages() []string {
	return []string{"Indonesia", "Inggris", "Bali", "Jawa", "Sunda", "Minang", "Batak", "Bugis", "Lainnya"}
}
func ValidLanguage(value string) bool {
	for _, language := range Languages() {
		if value == language {
			return true
		}
	}
	return false
}
