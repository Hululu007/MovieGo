package moviego

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

// sanitizeLenientJSON turns a relaxed JSON document (line/block comments,
// trailing commas, unquoted object keys, single-quoted strings) into strict JSON.
// It leaves string contents untouched.
func sanitizeLenientJSON(src string) string {
	var b strings.Builder
	b.Grow(len(src) + 16)
	n := len(src)
	i := 0
	// Pass 1: remove comments, convert single-quoted strings, quote bare keys.
	for i < n {
		c := src[i]
		switch {
		case c == '"' || c == '\'':
			quote := c
			if quote == '\'' {
				b.WriteByte('"')
			} else {
				b.WriteByte('"')
			}
			i++
			for i < n {
				ch := src[i]
				if ch == '\\' && i+1 < n {
					next := src[i+1]
					if quote == '\'' && next == '\'' {
						b.WriteByte('\'')
					} else if quote == '\'' && next == '"' {
						b.WriteString(`\"`)
					} else {
						b.WriteByte(ch)
						b.WriteByte(next)
					}
					i += 2
					continue
				}
				if ch == quote {
					i++
					break
				}
				if quote == '\'' && ch == '"' {
					b.WriteString(`\"`)
					i++
					continue
				}
				if ch == '\n' {
					// Unterminated string: keep as newline escape so JSON stays valid.
					b.WriteString(`\n`)
					i++
					continue
				}
				if ch == '\r' {
					i++
					continue
				}
				b.WriteByte(ch)
				i++
			}
			b.WriteByte('"')
		case c == '#':
			i++
			for i < n && src[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < n && src[i+1] == '/':
			if isURLSchemeBefore(src, i) {
				b.WriteByte(c)
				i++
				continue
			}
			i += 2
			for i < n && src[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < n && src[i+1] == '*':
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
			} else {
				i = n
			}
		default:
			b.WriteByte(c)
			i++
		}
	}
	text := b.String()

	// Pass 2: remove trailing commas before } or ] and quote unquoted keys.
	var out strings.Builder
	out.Grow(len(text) + 16)
	i = 0
	n = len(text)
	lastSig := byte(0) // last significant byte outside strings: '{', ',', etc.
	for i < n {
		c := text[i]
		if c == '"' {
			out.WriteByte(c)
			i++
			for i < n {
				ch := text[i]
				out.WriteByte(ch)
				i++
				if ch == '\\' && i < n {
					out.WriteByte(text[i])
					i++
					continue
				}
				if ch == '"' {
					break
				}
			}
			lastSig = '"'
			continue
		}
		if c == ',' {
			j := i + 1
			for j < n && (text[j] == ' ' || text[j] == '\t' || text[j] == '\n' || text[j] == '\r') {
				j++
			}
			if j < n && (text[j] == '}' || text[j] == ']') {
				i++ // drop trailing comma
				continue
			}
			out.WriteByte(c)
			lastSig = ','
			i++
			continue
		}
		if (lastSig == '{' || lastSig == ',') && isBareKeyStart(c) {
			// Try to read a bare key followed by ':'.
			j := i
			for j < n && isBareKeyChar(text[j]) {
				j++
			}
			k := j
			for k < n && (text[k] == ' ' || text[k] == '\t' || text[k] == '\n' || text[k] == '\r') {
				k++
			}
			word := text[i:j]
			isURL := k+2 < n && text[k+1] == '/' && text[k+2] == '/'
			if k < n && text[k] == ':' && !isURL && word != "true" && word != "false" && word != "null" {
				out.WriteByte('"')
				out.WriteString(word)
				out.WriteByte('"')
				i = j
				lastSig = '"'
				continue
			}
		}
		if (lastSig == ':' || lastSig == ',' || lastSig == '[') && isBareValueStart(c) {
			j := i
			for j < n && !isBareValueEnd(text[j]) {
				j++
			}
			token := strings.TrimSpace(text[i:j])
			if token != "" && token != "true" && token != "false" && token != "null" && !jsonNumberRe.MatchString(token) {
				if b, err := json.Marshal(token); err == nil {
					out.Write(b)
					i = j
					lastSig = '"'
					continue
				}
			}
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			out.WriteByte(c)
			i++
			continue
		}
		out.WriteByte(c)
		lastSig = c
		i++
	}
	return out.String()
}

var jsonNumberRe = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?$`)

// isURLSchemeBefore reports whether the "//" at slash follows a scheme such as
// "https:", so bare URL values are not mistaken for line comments.
func isURLSchemeBefore(src string, slash int) bool {
	if slash < 2 || src[slash-1] != ':' {
		return false
	}
	j := slash - 2
	start := j
	for j >= 0 {
		c := src[j]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.' {
			j--
			continue
		}
		break
	}
	return j < start
}

func isBareKeyStart(c byte) bool {
	return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isBareValueStart(c byte) bool {
	switch c {
	case '{', '}', '[', ']', '"', '\'', ',', ':', ' ', '\t', '\n', '\r', '#', ';':
		return false
	}
	return true
}

func isBareValueEnd(c byte) bool {
	switch c {
	case ',', '}', ']', ' ', '\t', '\n', '\r', '#', ';':
		return true
	}
	return false
}

func isBareKeyChar(c byte) bool {
	return isBareKeyStart(c) || (c >= '0' && c <= '9') || c == '-' || c == '.'
}

// jsonLooksStructured reports whether the text starts with a JSON object or
// array, skipping leading line or block comments.
func jsonLooksStructured(s string) bool {
	t := strings.TrimSpace(strings.TrimPrefix(s, "\uFEFF"))
	for {
		switch {
		case strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#"):
			idx := strings.IndexByte(t, '\n')
			if idx < 0 {
				return false
			}
			t = strings.TrimSpace(t[idx+1:])
			continue
		case strings.HasPrefix(t, "/*"):
			idx := strings.Index(t[2:], "*/")
			if idx < 0 {
				return false
			}
			t = strings.TrimSpace(t[2+idx+2:])
			continue
		}
		break
	}
	return strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[")
}

// validUTF8Prefix keeps the leading valid UTF-8 portion of b.
func validUTF8Prefix(b []byte) string {
	for len(b) > 0 && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return string(b)
}
