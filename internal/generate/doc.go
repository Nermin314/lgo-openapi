package generate

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// docSummary splits a Go doc comment into an OpenAPI summary (its first
// sentence) and description (the rest). Go convention starts a doc comment
// with the declared name, which reads badly as a heading, so
// "Index lists posts." becomes "Lists posts.".
func docSummary(name, doc string) (summary, description string) {
	doc = strings.TrimSpace(doc)
	if doc == "" {
		return "", ""
	}
	paras := strings.Split(doc, "\n\n")
	first := strings.Join(strings.Fields(paras[0]), " ")

	summary, rest := first, ""
	if i := strings.Index(first, ". "); i >= 0 {
		summary, rest = first[:i+1], strings.TrimSpace(first[i+2:])
	}
	if trimmed, ok := strings.CutPrefix(summary, name+" "); ok {
		summary = upperFirst(trimmed)
	}

	tail := []string{}
	if rest != "" {
		tail = append(tail, rest)
	}
	for _, p := range paras[1:] {
		if p = strings.TrimSpace(p); p != "" {
			tail = append(tail, p)
		}
	}

	return summary, strings.Join(tail, "\n\n")
}

// packageBlurb describes a handler package for its tag:
// "Package posts is the JSON API for blog posts." becomes
// "Package `app/handlers/api/posts` — the JSON API for blog posts.".
func packageBlurb(pkgPath, pkgName, doc string) string {
	first, _ := docSummary("", doc)
	if first == "" {
		return ""
	}
	if s, ok := strings.CutPrefix(first, "Package "+pkgName+" "); ok {
		first = strings.TrimPrefix(s, "is ")
	}

	return "Package `" + pkgPath + "` — " + first
}

func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}

	return string(unicode.ToUpper(r)) + s[n:]
}

func lowerFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}

	return string(unicode.ToLower(r)) + s[n:]
}
