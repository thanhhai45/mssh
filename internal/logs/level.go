package logs

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

type Level string

const (
	LevelError Level = "err"
	LevelWarn  Level = "warn"
	LevelInfo  Level = "info"
)

const MaxLineBytes = 4096

type Line struct {
	Text      string `json:"text"`
	Level     Level  `json:"level"`
	MarkStart int    `json:"markStart,omitempty"`
	MarkEnd   int    `json:"markEnd,omitempty"`
}

var escapes = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)")

func Classify(raw string) Line {
	text := clean(raw)
	line := Line{Text: text, Level: LevelInfo}
	if level, start, end := markOf(text); level != LevelInfo {
		line.Level = level
		line.MarkStart = utf16Length(text[:start])
		line.MarkEnd = line.MarkStart + utf16Length(text[start:end])
	}
	return line
}

func markOf(text string) (Level, int, int) {
	best, bestStart, bestEnd := LevelInfo, 0, 0
	for start := 0; start < len(text); {
		if !isWordByte(text[start]) {
			start++
			continue
		}
		end := start
		for end < len(text) && isWordByte(text[end]) {
			end++
		}
		level, markStart, markEnd := levelAt(text, start, end)
		if level == LevelError {
			return level, markStart, markEnd
		}
		if level == LevelWarn && best == LevelInfo {
			best, bestStart, bestEnd = level, markStart, markEnd
		}
		start = end
	}
	return best, bestStart, bestEnd
}

func levelAt(text string, start, end int) (Level, int, int) {
	word := text[start:end]
	before := byte(0)
	if start > 0 {
		before = text[start-1]
	}
	after := byte(0)
	if end < len(text) {
		after = text[end]
	}

	if level := shoutedLevel(word); level != LevelInfo {
		return level, start, end
	}
	if before == '[' && after == ']' {
		return bracketLevel(word), start, end
	}
	if len(word) == 3 && after == ' ' && (word[0] == '4' || word[0] == '5') && isStatus(word) &&
		(followsHTTPVersion(text[:start]) || followsCompleted(text[:start])) {
		if word[0] == '5' {
			return LevelError, start, end
		}
		return LevelWarn, start, end
	}
	if word == "level" && after == '=' {
		valueStart := end + 1
		if valueStart < len(text) && text[valueStart] == '"' {
			valueStart++
		}
		valueEnd := wordEnd(text, valueStart)
		return namedLevel(text[valueStart:valueEnd], false), valueStart, valueEnd
	}
	if (word == "level" || word == "severity") && before == '"' && strings.HasPrefix(text[end:], `":`) {
		valueStart := end + 2
		if valueStart < len(text) && text[valueStart] == ' ' {
			valueStart++
		}
		if valueStart >= len(text) || text[valueStart] != '"' {
			return LevelInfo, 0, 0
		}
		valueStart++
		valueEnd := wordEnd(text, valueStart)
		if valueEnd >= len(text) || text[valueEnd] != '"' {
			return LevelInfo, 0, 0
		}
		return namedLevel(text[valueStart:valueEnd], true), valueStart, valueEnd
	}
	return LevelInfo, 0, 0
}

func shoutedLevel(word string) Level {
	switch word {
	case "ERROR", "FATAL", "CRIT", "CRITICAL", "PANIC", "EMERG", "EMERGENCY", "ALERT":
		return LevelError
	case "WARN", "WARNING":
		return LevelWarn
	}
	return LevelInfo
}

func bracketLevel(word string) Level {
	switch word {
	case "error", "crit", "alert", "emerg":
		return LevelError
	case "warn":
		return LevelWarn
	}
	return LevelInfo
}

func namedLevel(word string, anyCase bool) Level {
	for _, name := range []string{"error", "fatal", "panic", "crit", "critical"} {
		if word == name || anyCase && strings.EqualFold(word, name) {
			return LevelError
		}
	}
	for _, name := range []string{"warn", "warning"} {
		if word == name || anyCase && strings.EqualFold(word, name) {
			return LevelWarn
		}
	}
	return LevelInfo
}

func isStatus(word string) bool {
	return word[1] >= '0' && word[1] <= '9' && word[2] >= '0' && word[2] <= '9'
}

func followsHTTPVersion(before string) bool {
	trimmed, found := strings.CutSuffix(before, `" `)
	if !found {
		return false
	}
	version := len(trimmed)
	for version > 0 && (trimmed[version-1] == '.' || trimmed[version-1] >= '0' && trimmed[version-1] <= '9') {
		version--
	}
	return version < len(trimmed) && strings.HasSuffix(trimmed[:version], "HTTP/")
}

func followsCompleted(before string) bool {
	trimmed, found := strings.CutSuffix(before, "Completed ")
	return found && (trimmed == "" || !isWordByte(trimmed[len(trimmed)-1]))
}

func wordEnd(text string, start int) int {
	end := start
	for end < len(text) && isWordByte(text[end]) {
		end++
	}
	return end
}

func isWordByte(character byte) bool {
	return character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
		character >= '0' && character <= '9' || character == '_'
}

func clean(raw string) string {
	text := strings.TrimRight(raw, "\r\n")
	if strings.IndexByte(text, 0x1b) >= 0 {
		text = escapes.ReplaceAllString(text, "")
	}
	text = strings.ToValidUTF8(text, "�")
	if len(text) > MaxLineBytes {
		cut := MaxLineBytes
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut] + "…"
	}
	return text
}

func utf16Length(text string) int {
	length := 0
	for index := 0; index < len(text); {
		if text[index] < utf8.RuneSelf {
			length++
			index++
			continue
		}
		character, size := utf8.DecodeRuneInString(text[index:])
		length++
		if character >= 0x10000 {
			length++
		}
		index += size
	}
	return length
}
