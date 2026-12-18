package feature_test

import (
	"app/support/releaseinfo"
	"app/tests"
	"testing"
)

func TestReleaseIdentityIsPublicUncachedAndExact(t *testing.T) {
	previous := releaseinfo.Commit
	releaseinfo.Commit = "0123456789abcdef0123456789abcdef01234567"
	t.Cleanup(func() { releaseinfo.Commit = previous })

	tests.New(t).NewBrowser().Get("/.well-known/gumchord-release").AssertOK().
		AssertHeader("Cache-Control", "no-store, private").
		AssertHeader("X-Robots-Tag", "noindex, nofollow").
		AssertHeaderMissing("Set-Cookie").
		AssertJSONPath("commit", releaseinfo.Commit)
}

func TestReleaseIdentityFailsClosedWithoutBuildCommit(t *testing.T) {
	previous := releaseinfo.Commit
	releaseinfo.Commit = "unknown"
	t.Cleanup(func() { releaseinfo.Commit = previous })

	tests.New(t).NewBrowser().Get("/.well-known/gumchord-release").AssertStatus(503).
		AssertHeader("Cache-Control", "no-store, private").
		AssertHeader("X-Robots-Tag", "noindex, nofollow")
}
