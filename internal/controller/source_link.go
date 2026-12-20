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
// format, the name prefix is preserved. Optional 3rd segment "name$thumb$url"
// is preserved as chapter thumbnail (thumb first, url last).
func decodeSourceURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	name := ""
	payload := raw
	thumb := ""
	if sep := strings.Index(payload, "$"); sep > 0 {
		left := strings.TrimSpace(payload[:sep])
		right := strings.TrimSpace(payload[sep+1:])
		// Support optional 3rd segment: name$thumb$url (user-specified) or name$url$thumb (compat)
		if sep2 := strings.Index(right, "$"); sep2 > 0 {
			a := strings.TrimSpace(right[:sep2])
			b := strings.TrimSpace(right[sep2+1:])
			isImg := func(s string) bool {
				ls := strings.ToLower(s)
				return strings.Contains(ls, ".jpg") || strings.Contains(ls, ".jpeg") || strings.Contains(ls, ".png") || strings.Contains(ls, ".webp") || strings.Contains(ls, ".gif")
			}
			isURLLike := func(s string) bool {
				return strings.Contains(s, "-base64(") || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || looksLikeBase64URL(s) || strings.Contains(s, "/")
			}
			// name$url$thumb
			if isURLLike(a) && isImg(b) {
				name = left
				payload = a
				thumb = decodeSourceURLPayload(b)
			} else if isImg(a) && isURLLike(b) {
				// name$thumb$url
				name = left
				payload = b
				thumb = decodeSourceURLPayload(a)
			} else if isURLLike(b) {
				// default to name$thumb$url per user spec
				name = left
				payload = b
				thumb = decodeSourceURLPayload(a)
			} else if isURLLike(a) {
				name = left
				payload = a
				thumb = decodeSourceURLPayload(b)
			}
		}
		// "name$url" form: left is chapter/episode name, right is URL or encoded URL.
		if name == "" && right != "" && (strings.Contains(right, "-base64(") || strings.HasPrefix(right, "http://") || strings.HasPrefix(right, "https://") || looksLikeBase64URL(right)) {
			name = left
			payload = right
		}
	}

	decoded := decodeSourceURLPayload(payload)
	if name != "" {
		if thumb != "" {
			// keep output as name$url$thumb? No: internal normalized form keeps name$url$thumb for app compatibility
			// but input format is name$thumb$url (per source config). We normalize to name$decodedUrl$thumb.
			return name + "$" + decoded + "$" + thumb
		}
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
	out := make([]string, 0, len(parts))
	isImg := func(s string) bool {
		ls := strings.ToLower(s)
		return strings.Contains(ls, ".jpg") || strings.Contains(ls, ".jpeg") || strings.Contains(ls, ".png") || strings.Contains(ls, ".webp") || strings.Contains(ls, ".gif")
	}
	for i := 0; i < len(parts); i++ {
		part := strings.TrimSpace(parts[i])
		if part == "" {
			continue
		}
		// 支持格式：标题#封面$地址 （# 分割后：["标题","封面$地址"]）
		if !strings.Contains(part, "$") && !isImg(part) && i+1 < len(parts) {
			next := strings.TrimSpace(parts[i+1])
			if strings.Contains(next, "$") {
				// 组合为 标题$封面$地址 交给 decodeSourceURL 处理
				merged := part + "$" + next
				out = append(out, decodeSourceURL(merged))
				i++
				continue
			}
		}
		// 如果是单独图片段（#封面），附加到上一条作为封面
		if !strings.Contains(part, "$") && isImg(part) && len(out) > 0 {
			prev := out[len(out)-1]
			// prev 已 decode 为 name$url 或 name$url$thumb
			if strings.Count(prev, "$") == 1 {
				out[len(out)-1] = prev + "$" + decodeSourceURLPayload(part)
			}
			continue
		}
		out = append(out, decodeSourceURL(part))
	}
	return strings.Join(out, "#")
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
