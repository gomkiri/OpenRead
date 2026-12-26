package translate

import (
	"testing"
	"time"
)

func TestVolcSignatureIncludesCanonicalHeaderSeparator(t *testing.T) {
	date := time.Date(2026, time.October, 20, 3, 4, 5, 0, time.UTC)
	body := []byte(`{"SourceLanguage":"en","TargetLanguage":"zh","TextList":["Hello."]}`)
	got := signV4(
		"example-id", "example-secret", date, "POST", "/",
		"Action=TranslateText&Version=2020-06-01", body, "translate.volcengineapi.com",
	)
	const want = "HMAC-SHA256 Credential=example-id/20261020/cn-north-1/translate/request, " +
		"SignedHeaders=content-type;host;x-content-sha256;x-date, " +
		"Signature=cc659389e28375cbf707276a8d521e0af88bff6edf994a5f067d42c4cbc35c6b"
	if got != want {
		t.Fatalf("Authorization = %q, want %q", got, want)
	}
}
