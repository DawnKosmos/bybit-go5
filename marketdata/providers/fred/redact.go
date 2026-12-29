package fred

import (
	"net/url"
	"regexp"
	"strings"
)

// WHY Redaction vor jeder Ausgabe: FRED übergibt den API-Key als
// Query-Parameter; http.Client-Fehler und Response-Texte enthalten die
// vollständige URL und würden sonst Secrets in Logs/Captures/Fehler
// schreiben (Provider-Plan §4.1, §9).
var apiKeyQuery = regexp.MustCompile(`(?i)(api_key=)[^&\s"']+`)

const redacted = "***REDACTED***"

func redact(s string, key string) string {
	if key != "" {
		// WHY exakter Key zuerst: kann auch in Cookie-/Header-Texten
		// oder URL-kodierter Form auftauchen.
		s = strings.ReplaceAll(s, key, redacted)
		if enc := url.QueryEscape(key); enc != key {
			s = strings.ReplaceAll(s, enc, redacted)
		}
	}
	return apiKeyQuery.ReplaceAllString(s, "${1}"+redacted)
}

func redactBody(b []byte, key string) []byte {
	return []byte(redact(string(b), key))
}
