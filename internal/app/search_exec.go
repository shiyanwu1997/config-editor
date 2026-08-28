package app

import (
	"os"
	"regexp"
	"strings"
)

func compileSearchRegex(pattern string, caseSensitive bool) (*regexp.Regexp, error) {
	if !caseSensitive {
		pattern = "(?i)" + pattern
	}
	return regexp.Compile(pattern)
}

// SearchRunner executes a search across files and returns results.
type SearchRunner struct {
	collector *FileCollector
	resolver  *PathResolver
}

func NewSearchRunner(c *FileCollector, r *PathResolver) *SearchRunner {
	return &SearchRunner{collector: c, resolver: r}
}

func (s *SearchRunner) Search(sess *Session, opts SearchOptions) ([]SearchResult, int, error) {
	files, err := s.collector.Collect()
	if err != nil {
		return nil, 0, err
	}
	files = FilterFiles(files, sess)
	matcher, err := BuildMatcher(opts)
	if err != nil {
		return nil, 0, err
	}
	var results []SearchResult
	totalMatches := 0
	for _, rel := range files {
		if !fileMatchesGlob(rel, opts.FileGlob) {
			continue
		}
		full, err := s.resolver.Resolve(rel)
		if err != nil {
			continue
		}
		content, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		lines := strings.Split(string(content), "\n")
		var matches []SearchMatch
		for i, line := range lines {
			if matcher(line) {
				matches = append(matches, SearchMatch{Line: i + 1, Content: line})
			}
		}
		if len(matches) > 0 {
			results = append(results, SearchResult{Path: rel, Matches: matches})
			totalMatches += len(matches)
		}
	}
	return results, totalMatches, nil
}

// ReplacePreview computes what would change without touching disk.
type ReplacePreview struct {
	Path   string   `json:"path"`
	Before []string `json:"before"`
	After  []string `json:"after"`
}

func (s *SearchRunner) PreviewReplace(sess *Session, opts SearchOptions, replace string) ([]ReplacePreview, int, error) {
	files, err := s.collector.Collect()
	if err != nil {
		return nil, 0, err
	}
	files = FilterFiles(files, sess)
	matcher, err := BuildMatcher(opts)
	if err != nil {
		return nil, 0, err
	}
	_ = matcher

	var previews []ReplacePreview
	totalReplaced := 0
	for _, rel := range files {
		if !fileMatchesGlob(rel, opts.FileGlob) {
			continue
		}
		full, err := s.resolver.Resolve(rel)
		if err != nil {
			continue
		}
		content, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		old := string(content)
		var newStr string
		if opts.Regex {
			re, err := compileSearchRegex(opts.Query, opts.CaseSensitive)
			if err != nil {
				continue
			}
			newStr = re.ReplaceAllString(old, replace)
		} else {
			newStr = replaceAllLiteral(old, opts.Query, replace, opts.CaseSensitive)
		}
		if newStr == old {
			continue
		}
		before := strings.Split(old, "\n")
		after := strings.Split(newStr, "\n")
		previews = append(previews, ReplacePreview{Path: rel, Before: before, After: after})
		totalReplaced += strings.Count(old, opts.Query)
	}
	return previews, totalReplaced, nil
}

func replaceAllLiteral(s, old, new string, caseSensitive bool) string {
	if caseSensitive {
		return strings.ReplaceAll(s, old, new)
	}
	// Case-insensitive literal replace.
	lowered := strings.ToLower(s)
	loweredOld := strings.ToLower(old)
	var b strings.Builder
	pos := 0
	for {
		idx := strings.Index(lowered[pos:], loweredOld)
		if idx < 0 {
			b.WriteString(s[pos:])
			break
		}
		b.WriteString(s[pos : pos+idx])
		b.WriteString(new)
		pos += idx + len(old)
	}
	return b.String()
}
