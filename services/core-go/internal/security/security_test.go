package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func signPayload(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyGitHubSignature(t *testing.T) {
	secret := "test-webhook-secret"
	payload := []byte(`{"action":"opened","number":42}`)
	validSig := signPayload(secret, payload)

	tests := []struct {
		name   string
		secret string
		sig    string
		want   bool
	}{
		{"valid signature", secret, validSig, true},
		{"wrong secret", "other-secret", validSig, false},
		{"empty secret rejected", "", validSig, false},
		{"missing prefix", secret, validSig[7:], false},
		{"tampered hex", secret, "sha256=deadbeef", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := VerifyGitHubSignature(tc.secret, payload, tc.sig); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseGitHubPRURL_SSRFProtection(t *testing.T) {
	valid, err := ParseGitHubPRURL("https://github.com/octocat/hello-world/pull/123")
	if err != nil {
		t.Fatalf("expected valid PR URL, got error: %v", err)
	}
	if valid.FullName() != "octocat/hello-world" || valid.Number != 123 {
		t.Fatalf("unexpected ref: %+v", valid)
	}
	if valid.APIDiffURL() != "https://api.github.com/repos/octocat/hello-world/pulls/123" {
		t.Fatalf("unexpected api url: %s", valid.APIDiffURL())
	}

	malicious := []string{
		"http://github.com/octocat/hello-world/pull/123",          // non-HTTPS
		"https://127.0.0.1/octocat/hello-world/pull/123",          // loopback SSRF
		"https://169.254.169.254/latest/meta-data/pull/1",         // cloud metadata SSRF
		"https://github.com@evil.com/octocat/hello-world/pull/1",  // userinfo spoofing
		"https://evil.com/github.com/octocat/hello-world/pull/1",  // wrong host
		"https://github.com/../etc/pull/1",                        // path traversal
		"https://github.com/octocat/hello-world/issues/123",       // not a PR
		"https://github.com/octocat/hello-world/pull/0",           // invalid PR number
	}

	for _, raw := range malicious {
		if _, err := ParseGitHubPRURL(raw); err == nil {
			t.Fatalf("expected URL %q to be rejected, but it passed", raw)
		}
	}
}
