package models

import (
	"regexp"
	"strings"
)

var collaborationName = regexp.MustCompile(`(?i)\s(?:feat\.?|ft\.?|featuring|with)\s`)

func SingleArtistName(name string, singleIdentity bool) bool {
	return singleIdentity || (!strings.Contains(name, ",") && !collaborationName.MatchString(name))
}
