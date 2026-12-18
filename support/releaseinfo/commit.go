package releaseinfo

import "regexp"

var Commit = "unknown"

var commitPattern = regexp.MustCompile(`^[a-f0-9]{40}$`)

func Known() bool {
	return commitPattern.MatchString(Commit)
}
