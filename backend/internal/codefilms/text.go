package codefilms

import (
	"regexp"
	"strings"
)

// The text files of a Lemo-Opuscar film folder are free-form Markdown written by
// the plugin. These helpers only pick out what the post draft needs; anything they
// cannot find is simply left out (the owner edits the draft before posting).

// TitleFrom is the film's title: the first "# " heading of TREATMENT.md without a
// trailing " — Treatment" (any dash), else "".
func TitleFrom(treatment string) string {
	for _, line := range strings.Split(treatment, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "# ") {
			continue
		}
		t := strings.TrimSpace(strings.TrimPrefix(line, "# "))
		for _, sep := range []string{" — ", " – ", " - "} {
			if i := strings.LastIndex(t, sep); i > 0 && strings.EqualFold(strings.TrimSpace(t[i+len(sep):]), "treatment") {
				t = strings.TrimSpace(t[:i])
			}
		}
		return t
	}
	return ""
}

// LoglineFrom is the first plain paragraph after a heading that names the logline.
func LoglineFrom(treatment string) string {
	lines := strings.Split(strings.ReplaceAll(treatment, "\r\n", "\n"), "\n")
	in := false
	var para []string
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "#") {
			if len(para) > 0 {
				break
			}
			in = strings.Contains(strings.ToLower(line), "logline")
			continue
		}
		if !in {
			continue
		}
		if line == "" {
			if len(para) > 0 {
				break
			}
			continue
		}
		// A list or a table is not the logline sentence.
		if strings.HasPrefix(line, "-") || strings.HasPrefix(line, "*") || strings.HasPrefix(line, "|") || strings.HasPrefix(line, ">") {
			if len(para) > 0 {
				break
			}
			continue
		}
		para = append(para, line)
	}
	return plainMarkdown(strings.Join(para, " "))
}

var mdEmphasis = regexp.MustCompile("[*_`]+")

func plainMarkdown(s string) string { return strings.TrimSpace(mdEmphasis.ReplaceAllString(s, "")) }

var urlRe = regexp.MustCompile(`https?://[^\s|)>\]]+`)

// SourcesFrom lists every link in FACTS.md once, in order (trailing punctuation dropped).
func SourcesFrom(facts string) []string {
	seen := map[string]bool{}
	var out []string
	for _, u := range urlRe.FindAllString(facts, -1) {
		u = strings.TrimRight(u, ".,;:'\"")
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	return out
}

// localPath matches a path on the owner's machine (C:/…, C:\…, /c/Users/…): never posted.
var localPath = regexp.MustCompile(`(?i)\b[a-z]:[\\/]|(^|\s)/[a-z]/(users|home)/`)

// PublicCredits is CREDITS without the lines that hold a path on the owner's machine.
func PublicCredits(credits string) string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(credits, "\r\n", "\n"), "\n") {
		if localPath.MatchString(line) {
			continue
		}
		out = append(out, strings.TrimRight(line, " \t"))
	}
	return strings.TrimSpace(collapseBlank(strings.Join(out, "\n")))
}

func collapseBlank(s string) string {
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	return s
}

// MaxDescriptionBytes is YouTube's description limit (the publish route checks bytes too).
const MaxDescriptionBytes = 5000

// DraftDescription is the post description proposed for a film: the logline, the
// sources from FACTS.md and the public credits. Parts that do not fit are left out
// from the end (credits first, then sources one by one).
func DraftDescription(treatment, facts, credits string) string {
	logline := LoglineFrom(treatment)
	sources := SourcesFrom(facts)
	pub := PublicCredits(credits)
	build := func(nSources int, withCredits bool) string {
		var parts []string
		if logline != "" {
			parts = append(parts, logline)
		}
		if nSources > 0 {
			parts = append(parts, "แหล่งอ้างอิง · Sources\n"+strings.Join(sources[:nSources], "\n"))
		}
		if withCredits && pub != "" {
			parts = append(parts, pub)
		}
		return strings.Join(parts, "\n\n")
	}
	if d := build(len(sources), true); len(d) <= MaxDescriptionBytes {
		return d
	}
	for n := len(sources); n >= 0; n-- {
		if d := build(n, false); len(d) <= MaxDescriptionBytes {
			return d
		}
	}
	return truncateBytes(logline, MaxDescriptionBytes)
}

// truncateBytes cuts s to at most n bytes without splitting a UTF-8 letter.
func truncateBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && n < len(s) && (s[n]&0xC0) == 0x80 {
		n--
	}
	return s[:n]
}
