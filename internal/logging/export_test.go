package logging

// SetEmbeddedPostHogTokenForTest overrides the GoReleaser-embedded token in tests.
func SetEmbeddedPostHogTokenForTest(token string) {
	embeddedPostHogToken = token
}
