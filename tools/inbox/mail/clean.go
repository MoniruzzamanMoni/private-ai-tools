package mail

import (
	"html"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// QuoteMark is put above quoted or forwarded text. The text itself is kept,
// because a scam can hide there.
const QuoteMark = "[Earlier message, quoted or forwarded:]"

var (
	reDrop   = regexp.MustCompile(`(?is)<!--.*?-->|<(?:script|style|head|title)\b.*?</(?:script|style|head|title)\s*>`)
	reLink   = regexp.MustCompile(`(?is)<a\b[^>]*?\bhref\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))[^>]*>(.*?)</a\s*>`)
	reBreak  = regexp.MustCompile(`(?i)<br\s*/?>|</(?:p|div|tr|li|h[1-6]|table|blockquote)\s*>`)
	reTag    = regexp.MustCompile(`(?s)<[^>]*>`)
	reSpaces = regexp.MustCompile(`[ \t\x{00a0}]+`)
	reBlank  = regexp.MustCompile(`\n{3,}`)
	reHidden = regexp.MustCompile(`[\x{00ad}\x{200b}-\x{200f}\x{202a}-\x{202e}\x{2060}-\x{2064}\x{feff}]`)
	reQuote  = regexp.MustCompile(`(?i)^(?:on .{5,200} wrote:|-{3,}\s*(?:original|forwarded) message\s*-{3,})$`)
	reURL    = regexp.MustCompile(`(?i)\bhttps?://[^\s<>"')\]]+`)
)

func htmlToText(s string) string {
	if s == "" {
		return ""
	}
	s = reDrop.ReplaceAllString(s, " ")
	// Show where a link really goes: its visible words can lie.
	s = reLink.ReplaceAllStringFunc(s, func(a string) string {
		m := reLink.FindStringSubmatch(a)
		href := html.UnescapeString(m[1] + m[2] + m[3])
		label := strings.TrimSpace(reTag.ReplaceAllString(m[4], " "))
		if !strings.HasPrefix(strings.ToLower(href), "http") || html.UnescapeString(label) == href {
			return label
		}
		return label + " (link goes to " + html.EscapeString(href) + ")"
	})
	s = strings.Join(strings.Fields(s), " ")
	s = reBreak.ReplaceAllString(s, "\n")
	return html.UnescapeString(reTag.ReplaceAllString(s, " "))
}

// Clean removes signatures, invisible characters and empty space, marks quoted
// text, and cuts very long emails. It reports whether the text was cut.
func Clean(s string) (string, bool) {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	s = reHidden.ReplaceAllString(s, "")
	var out []string
	quoted, signature := false, false
	for _, raw := range strings.Split(s, "\n") {
		line := strings.TrimSpace(reSpaces.ReplaceAllString(raw, " "))
		isQuote := strings.HasPrefix(line, ">")
		starts := isQuote || reQuote.MatchString(line)
		if strings.TrimRight(raw, " ") == "--" {
			signature = true
			continue
		}
		if starts {
			signature = false
			if !quoted {
				quoted = true
				out = append(out, QuoteMark)
			}
		}
		if signature {
			continue
		}
		if isQuote {
			line = strings.TrimLeft(line, "> ")
		}
		out = append(out, line)
	}
	s = strings.TrimSpace(reBlank.ReplaceAllString(strings.Join(out, "\n"), "\n\n"))
	if r := []rune(s); len(r) > MaxText {
		return string(r[:MaxText]), true
	}
	return s, false
}

// linkSites lists the sites that links in the text really lead to.
func linkSites(s string) []string {
	seen := map[string]bool{}
	for _, u := range reURL.FindAllString(s, -1) {
		if p, err := url.Parse(strings.TrimRight(u, ".,;:!?")); err == nil && p.Hostname() != "" {
			seen[Site(p.Hostname())] = true
		}
	}
	out := make([]string, 0, len(seen))
	for h := range seen {
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}

// Site shortens a host name to the part its owner registered, so
// "login.bank.com.evil.co" becomes "evil.co". It knows the common
// two-part endings such as com.bd, not the full public suffix list.
func Site(host string) string {
	p := strings.Split(strings.ToLower(strings.TrimSuffix(host, ".")), ".")
	n := 2
	if len(p) > 2 && len(p[len(p)-1]) == 2 {
		switch p[len(p)-2] {
		case "com", "co", "org", "net", "gov", "edu", "ac", "mil":
			n = 3
		}
	}
	if len(p) <= n || strings.Trim(host, "0123456789.") == "" {
		return strings.Join(p, ".")
	}
	return strings.Join(p[len(p)-n:], ".")
}
