package curlcmd

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

// Request is a parsed curl invocation.
type Request struct {
	Method  string
	URL     string
	Headers map[string]string
	Cookies string
	Body    string
}

// Parse reads a bash-style curl command, including Chrome "Copy as cURL" output.
func Parse(raw string) (*Request, error) {
	joined := joinContinuations(raw)
	tokens, err := tokenize(joined)
	if err != nil {
		return nil, err
	}
	if len(tokens) == 0 {
		return nil, fmt.Errorf("empty curl command")
	}
	if tokens[0] != "curl" {
		return nil, fmt.Errorf("expected command to start with curl")
	}

	req := &Request{
		Method:  "GET",
		Headers: map[string]string{},
	}

	args := tokens[1:]
	for i := 0; i < len(args); i++ {
		arg := args[i]
		next := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("missing value for %s", arg)
			}
			i++
			return args[i], nil
		}

		switch {
		case arg == "--url":
			v, err := next()
			if err != nil {
				return nil, err
			}
			req.URL = v
		case arg == "-X" || arg == "--request":
			v, err := next()
			if err != nil {
				return nil, err
			}
			req.Method = strings.ToUpper(v)
		case arg == "-H" || arg == "--header":
			v, err := next()
			if err != nil {
				return nil, err
			}
			name, value, ok := strings.Cut(v, ":")
			if !ok {
				return nil, fmt.Errorf("invalid header %q", v)
			}
			req.Headers[strings.ToLower(strings.TrimSpace(name))] = strings.TrimSpace(value)
		case arg == "-b" || arg == "--cookie":
			v, err := next()
			if err != nil {
				return nil, err
			}
			req.Cookies = v
		case arg == "--data-raw" || arg == "--data" || arg == "--data-binary" || arg == "-d" || arg == "--data-ascii":
			v, err := next()
			if err != nil {
				return nil, err
			}
			req.Body = v
			if req.Method == "GET" {
				req.Method = "POST"
			}
		case arg == "--compressed" || arg == "-s" || arg == "--silent" || arg == "-L" || arg == "--location" || arg == "-k" || arg == "--insecure":
			// ignored flags commonly present in copied commands
		case strings.HasPrefix(arg, "-"):
			// skip unknown flags that take no value; if the next token is not a flag, skip it too
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") && !looksLikeURL(args[i+1]) {
				i++
			}
		default:
			if req.URL == "" && looksLikeURL(arg) {
				req.URL = arg
			}
		}
	}

	if req.URL == "" {
		return nil, fmt.Errorf("curl command is missing a URL")
	}
	if _, err := url.Parse(req.URL); err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	if req.Cookies == "" {
		if c := req.Headers["cookie"]; c != "" {
			req.Cookies = c
		}
	}
	if req.Cookies == "" {
		return nil, fmt.Errorf("curl command is missing a cookie; copy a fresh request from the browser")
	}
	if req.Body == "" {
		return nil, fmt.Errorf("curl command is missing a request body")
	}
	return req, nil
}

func looksLikeURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func joinContinuations(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	var b strings.Builder
	lines := strings.Split(raw, "\n")
	for _, line := range lines {
		trimmed := strings.TrimRightFunc(line, unicode.IsSpace)
		if strings.HasSuffix(trimmed, "\\") {
			b.WriteString(strings.TrimSuffix(trimmed, "\\"))
			b.WriteByte(' ')
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func tokenize(s string) ([]string, error) {
	var tokens []string
	var cur strings.Builder
	inSingle := false
	inDouble := false
	escaped := false

	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
		}
	}

	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			cur.WriteByte(c)
			escaped = false
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
				continue
			}
			cur.WriteByte(c)
			continue
		}
		if inDouble {
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				inDouble = false
				continue
			}
			cur.WriteByte(c)
			continue
		}
		switch c {
		case '\\':
			escaped = true
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case ' ', '\t', '\n':
			flush()
		default:
			cur.WriteByte(c)
		}
	}
	if inSingle || inDouble {
		return nil, fmt.Errorf("unterminated quote in curl command")
	}
	if escaped {
		return nil, fmt.Errorf("trailing escape in curl command")
	}
	flush()
	return tokens, nil
}
