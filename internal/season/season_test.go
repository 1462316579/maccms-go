package season

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		title string
		series string
		season int
	}{
		{"持械入宋", "持械入宋", 1},
		{"持械入宋：第一季", "持械入宋", 1},
		{"持械入宋：第二季", "持械入宋", 2},
		{"持械入宋 第5季", "持械入宋", 5},
		{"Some Movie S01", "SomeMovie", 1},
		{"Some Movie Season 3", "SomeMovie", 3},
		{"前传", "前传", 0},
		{"番外", "番外", 99},
	}
	for _, c := range cases {
		s, n := Parse(c.title)
		if s != c.series || n != c.season {
			t.Errorf("Parse(%q) = (%q, %d), want (%q, %d)", c.title, s, n, c.series, c.season)
		}
	}
}
