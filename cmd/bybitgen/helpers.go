package main

import "strings"

// normalizeRespName returns the cleaned parameter name and its nesting depth based on leading '>' markers.
// depth: 0 = top-level, 1 = child ('> field'), 2 = grandchild ('>> field'), etc.
func normalizeRespName(s string) (string, int) {
	t := strings.TrimSpace(stripFormatting(s))
	if t == "" {
		return "", 0
	}
	depth := 0
	for i := 0; i < len(t) && t[i] == '>'; i++ {
		depth++
	}
	// trim leading '>' and whitespace after them
	t = strings.TrimSpace(strings.TrimLeft(t, ">"))
	// Remove trailing colon
	t = strings.TrimSuffix(t, ":")
	return t, depth
}

// parseTableRow splits a Markdown table row "| a | b | c |" into cells.
func parseTableRow(line string) []string {
	if strings.HasPrefix(line, "|") {
		line = line[1:]
	}
	if strings.HasSuffix(line, "|") {
		line = line[:len(line)-1]
	}
	parts := strings.Split(line, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// parseHTMLTableRow splits an HTML table row "<td>a</td><td>b</td><td>c</td>" into cells.
func parseHTMLTableRow(line string) []string {
	var cells []string
	// Simple HTML table cell extraction
	parts := strings.Split(line, "<td>")
	for i := 1; i < len(parts); i++ { // skip first empty part
		if endIdx := strings.Index(parts[i], "</td>"); endIdx >= 0 {
			cell := strings.TrimSpace(parts[i][:endIdx])
			cells = append(cells, cell)
		}
	}
	return cells
}

// stripFormatting removes simple Markdown formatting like links [text](url) and backticks, and HTML anchor tags.
func stripFormatting(s string) string {
	for _, tag := range []string{"<nobr>", "</nobr>", "<code>", "</code>", "<b>", "</b>", "<strong>", "</strong>"} {
		s = strings.ReplaceAll(s, tag, "")
	}
	// remove backticks
	s = strings.ReplaceAll(s, "`", "")

	// remove HTML anchor tags: <a href="...">text</a>
	for {
		start := strings.Index(s, "<a ")
		if start == -1 {
			start = strings.Index(s, "<a\t")
			if start == -1 {
				break
			}
		}
		// Find the end of the opening tag
		tagEnd := strings.Index(s[start:], ">")
		if tagEnd == -1 {
			break
		}
		tagEnd += start + 1

		// Find the closing tag
		closeStart := strings.Index(s[tagEnd:], "</a>")
		if closeStart == -1 {
			break
		}
		closeStart += tagEnd
		closeEnd := closeStart + 4

		// Extract the text content between the tags
		content := s[tagEnd:closeStart]
		s = s[:start] + content + s[closeEnd:]
	}

	// remove markdown links: [text](...)
	for {
		start := strings.Index(s, "[")
		mid := strings.Index(s, "](")
		end := strings.Index(s, ")")
		if start >= 0 && mid > start && end > mid {
			s = s[:start] + s[start+1:mid] + s[end+1:]
			continue
		}
		break
	}
	return strings.TrimSpace(s)
}

// cleanComment flattens whitespace and strips a few common HTML tags that appear in docs.
func cleanComment(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	repl := []string{"<li>", "</li>", "<ul>", "</ul>", "<br/>", "<br>", "<p>", "</p>"}
	for _, r := range repl {
		s = strings.ReplaceAll(s, r, " ")
	}
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

// toExported converts a param name like "baseCoin" or "base-coin" to an exported Go field name.
func toExported(name string) string {
	n := strings.TrimSpace(name)
	if n == "" {
		return ""
	}
	// replace separators with spaces
	seps := func(r rune) bool { return r == '-' || r == '_' || r == ' ' }
	parts := strings.FieldsFunc(n, seps)
	if len(parts) == 1 {
		// handle camelCase: uppercase the first rune
		return strings.ToUpper(parts[0][:1]) + parts[0][1:]
	}
	var sb strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		sb.WriteString(strings.ToUpper(p[:1]))
		if len(p) > 1 {
			sb.WriteString(p[1:])
		}
	}
	out := sb.String()
	// if starts with digit, prefix with X
	if len(out) > 0 && out[0] >= '0' && out[0] <= '9' {
		out = "X" + out
	}
	return out
}

// makeName returns a Go-style method/struct name based on HTTP method and path
func makeName(method, path string) string {
	// drop leading /v5/
	p := strings.TrimPrefix(path, "/v5/")
	parts := strings.Split(p, "/")
	var sb strings.Builder
	// Method-based prefix
	if method == "GET" {
		sb.WriteString("Get")
	} else {
		sb.WriteString("Post")
	}
	for _, part := range parts {
		if part == "" {
			continue
		}
		for _, seg := range strings.Split(part, "-") {
			sb.WriteString(strings.Title(seg))
		}
	}
	return sb.String()
}
