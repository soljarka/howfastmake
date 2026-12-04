package hc

import "testing"

func TestParseVersion(t *testing.T) {
	cases := map[string]string{
		"hc 0.1.22":              "0.1.22",
		"Python 3.11.7":          "3.11.7",
		"2.1.336 (Claude Code)":  "2.1.336",
		"git version 2.51.0\n":   "2.51.0",
		"gh version v2.60.1-rc1": "2.60.1",
	}
	for in, want := range cases {
		v, err := ParseVersion(in)
		if err != nil || FormatVersion(v) != want {
			t.Errorf("ParseVersion(%q) = %v, %v; want %s", in, v, err, want)
		}
	}
	if _, err := ParseVersion("no digits here"); err == nil {
		t.Error("want error for text without a version")
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b []int
		want int
	}{
		{[]int{0, 1, 22}, []int{0, 1, 22}, 0},
		{[]int{0, 1, 9}, []int{0, 1, 22}, -1},
		{[]int{0, 2}, []int{0, 1, 22}, 1},
		{[]int{3, 10}, []int{3, 10, 0}, 0},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%v, %v) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
