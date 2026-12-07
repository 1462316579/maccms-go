package controller

import (
	"encoding/base64"
	"strings"
)

// parseReaderSources preserves the stored chapter addresses for the admin form.
func parseReaderSources(from, url, server, note string) []map[string]string {
	if strings.HasPrefix(strings.TrimSpace(from), "[") {
		return ParseSourceList(from)
	}
	return ParseSourceListLegacy(from, url, server, note)
}

// normalizeSourceFrom keeps source/player codes stable and maps placeholder
// values used by the admin forms to an explicit "direct" source.
//
// Video sources use the configurable player code stored in the *_from field.
// Novel and manga sources additionally allow a direct link, which is stored
// with the reserved code "direct" so readers can render it without a parser.
func normalizeSourceFrom(from string) string {
	from = strings.TrimSpace(from)
	if from == "" || from == "no" || strings.EqualFold(from, "direct") {
		return "direct"
	}
	return from
}

// decodeSourceURL decodes a single URL that was stored in an encoded form.
// Supported encoded forms:
//   - PLAYER-CODE-base64(<url>)
//   - raw base64 of an http(s) URL
//
// Plain/direct URLs are returned unchanged. If the value is in "name$url"
// format, the name prefix is preserved.
func decodeSourceURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	name := ""
	payload := raw
	if sep := strings.Index(payload, "$"); sep > 0 {
		left := strings.TrimSpace(payload[:sep])
		right := strings.TrimSpace(payload[sep+1:])
		// "name$url" form: left is chapter/episode name, right is URL or encoded URL.
		if right != "" && (strings.Contains(right, "-base64(") || strings.HasPrefix(right, "http://") || strings.HasPrefix(right, "https://") || looksLikeBase64URL(right)) {
			name = left
			payload = right
		}
	}

	decoded := decodeSourceURLPayload(payload)
	if name != "" {
		return name + "$" + decoded
	}
	return decoded
}

func looksLikeBase64URL(s string) bool {
	if len(s) < 8 {
		return false
	}
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '+' || r == '/' || r == '=' || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func decodeSourceURLPayload(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	encoded := raw
	if idx := strings.Index(encoded, "-base64("); idx >= 0 {
		if strings.HasSuffix(encoded, ")") {
			encoded = strings.TrimSpace(encoded[idx+len("-base64(") : len(encoded)-1])
		}
	}

	if encoded == "" || strings.HasPrefix(encoded, "http://") || strings.HasPrefix(encoded, "https://") {
		return raw
	}

	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		decoded, err := enc.DecodeString(encoded)
		if err != nil {
			continue
		}
		url := strings.TrimSpace(string(decoded))
		if strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") {
			return url
		}
	}

	return raw
}

// decodeSourceURLs decodes every episode/chapter URL in a source group.
// URLs are separated by "#" (the storage format used by MacCMS).
func decodeSourceURLs(raw string) string {
	if raw == "" {
		return ""
	}
	parts := strings.Split(strings.ReplaceAll(raw, "\r", ""), "#")
	for i, part := range parts {
		parts[i] = decodeSourceURL(part)
	}
	return strings.Join(parts, "#")
}

// decodeSourceList normalizes a parsed source list so API consumers always
// receive usable direct/encoded URLs and a valid source code.
func decodeSourceList(list []map[string]string) []map[string]string {
	for i := range list {
		list[i]["from"] = normalizeSourceFrom(list[i]["from"])
		list[i]["url"] = decodeSourceURLs(list[i]["url"])
	}
	return list
}
