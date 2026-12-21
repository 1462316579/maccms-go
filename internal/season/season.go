package season

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	cnSeasonRe = regexp.MustCompile(`(?:第)?([一二三四五六七八九十百零〇两\d]+)[季部]`)
	enSeasonRe = regexp.MustCompile(`(?i)(?:season|s)\s*(\d+)`)
	cleanRe    = regexp.MustCompile(`[：:·\-\s]+`)
)

// cnMap maps Chinese numerals to integers.
var cnMap = map[rune]int{
	'零': 0, '〇': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4,
	'五': 5, '六': 6, '七': 7, '八': 8, '九': 9,
}

// cnToNum converts a Chinese numeral string to an int.
func cnToNum(s string) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	total, section := 0, 0
	for _, ch := range s {
		if v, ok := cnMap[ch]; ok {
			section = v
		} else if ch == '十' {
			if section == 0 {
				section = 1
			}
			total += section * 10
			section = 0
		} else if ch == '百' {
			if section == 0 {
				section = 1
			}
			total += section * 100
			section = 0
		}
	}
	return total + section
}

// specialSeasonMarkers maps special titles to their season numbers.
var specialSeasonMarkers = []struct {
	re        *regexp.Regexp
	seasonNum int
}{
	{regexp.MustCompile(`(?i)^(前传|起源)`), 0},
	{regexp.MustCompile(`(?i)(番外|特别篇|合集)$`), 99},
}

// Parse extracts the base series name and the season number from a title.
// The season number defaults to 1 when no season marker is found.
func Parse(title string) (seriesName string, seasonNum int) {
	seasonNum = 1
	base := title

	// 特殊规则：前传/起源 -> 0，番外/特别篇/合集 -> 99
	for _, sp := range specialSeasonMarkers {
		if sp.re.MatchString(strings.TrimSpace(base)) {
			seasonNum = sp.seasonNum
			break
		}
	}

	if seasonNum == 1 {
		if m := cnSeasonRe.FindStringSubmatch(title); len(m) > 1 {
			if n := cnToNum(m[1]); n > 0 {
				seasonNum = n
			}
			base = cnSeasonRe.ReplaceAllString(base, "")
		} else if m := enSeasonRe.FindStringSubmatch(title); len(m) > 1 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
				seasonNum = n
			}
			base = enSeasonRe.ReplaceAllString(base, "")
		}
	}

	base = cleanRe.ReplaceAllString(base, "")
	base = strings.TrimSpace(base)
	if base == "" {
		base = title
	}
	return base, seasonNum
}
