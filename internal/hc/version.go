// Package hc is the only package that talks to herdr-core. M1 holds only the
// minimum version check used by hfm doctor; the adapter itself is milestone M2.
package hc

import (
	"fmt"
	"strconv"
	"strings"
)

// MinVersion is the oldest herdr-core release hfm is known to work with.
const MinVersion = "0.1.22"

// ParseVersion extracts the first dotted version number from text such as
// "hc 0.1.22" or "Python 3.11.7" and returns its numeric parts.
func ParseVersion(text string) ([]int, error) {
	for _, field := range strings.Fields(text) {
		field = strings.TrimPrefix(field, "v")
		parts := strings.Split(field, ".")
		if len(parts) < 2 {
			continue
		}
		nums := make([]int, 0, len(parts))
		for _, p := range parts {
			// tolerate suffixes such as 1.2.3-rc1 or 1.2.3+meta in the last part
			p, _, _ = strings.Cut(p, "-")
			p, _, _ = strings.Cut(p, "+")
			n, err := strconv.Atoi(p)
			if err != nil {
				nums = nil
				break
			}
			nums = append(nums, n)
		}
		if nums != nil {
			return nums, nil
		}
	}
	return nil, fmt.Errorf("no version number in %q", strings.TrimSpace(text))
}

// CompareVersions returns -1, 0 or 1 as a is older than, equal to or newer than b.
// Missing parts count as zero.
func CompareVersions(a, b []int) int {
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// FormatVersion joins version parts with dots.
func FormatVersion(v []int) string {
	s := make([]string, len(v))
	for i, n := range v {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, ".")
}
