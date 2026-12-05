package fakeunifi

// Values that must never appear in tool output, errors, or logs.
const (
	// APIKey is the key that the fake controller accepts.
	APIKey = "fake-api-key-CANARY-3b9c" //nolint:gosec // test canary, not a credential
	// CanarySecret is placed in secret fields of fixtures (for example Wi-Fi passphrases).
	CanarySecret = "CANARY-SECRET-7f3a"
	// CanaryUnknown is placed in fields that the API contract does not define.
	CanaryUnknown = "CANARY-UNKNOWN-91bd"
)

// Canaries returns every value that must never appear in output.
func Canaries() []string {
	return []string{APIKey, CanarySecret, CanaryUnknown}
}
