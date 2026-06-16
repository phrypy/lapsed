// Package redact strips likely secrets out of job command-lines before lapsed
// ever prints them.
//
// This is on by default and for good reason: cron and launchd command-lines
// routinely carry inline API keys, tokens, and passwords, and lapsed's output
// can land in a terminal scrollback, a shell MOTD, or a scheduled digest file.
// Surfacing a job must never be the thing that leaks its secret. Redaction errs
// toward over-masking; --no-redact turns it off explicitly.
package redact

import "regexp"

// Sensitive matches KEY=VALUE / KEY VALUE pairs whose key name looks secret, an
// Authorization: Bearer header, and URL credentials. The value is replaced with
// a fixed marker so the shape of the command stays readable.
var (
	keyValue = regexp.MustCompile(`(?i)\b([A-Z0-9_]*(?:TOKEN|SECRET|PASSWORD|PASSWD|APIKEY|API_KEY|ACCESS_KEY|AUTH|BEARER|CLIENT_SECRET|PRIVATE_KEY)[A-Z0-9_]*)(\s*[=:]\s*|\s+)(\S+)`)
	bearer   = regexp.MustCompile(`(?i)(authorization:\s*bearer\s+)(\S+)`)
	urlCreds = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.\-]*://[^\s:/@]+:)([^\s@]+)(@)`)
)

const mask = "***"

// Command returns cmd with likely secrets masked.
func Command(cmd string) string {
	cmd = urlCreds.ReplaceAllString(cmd, `${1}`+mask+`${3}`)
	cmd = bearer.ReplaceAllString(cmd, `${1}`+mask)
	cmd = keyValue.ReplaceAllString(cmd, `${1}${2}`+mask)
	return cmd
}
