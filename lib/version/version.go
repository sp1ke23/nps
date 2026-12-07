package version

import "strings"

const VERSION = "0.26.41.1"

// Compulsory minimum version, Minimum downward compatibility to this version
func GetVersion() string {
	return "0.26.0"
}

// Compare compares numeric version components, ignoring a leading v and treating missing components as zero.
// It returns -1 if a precedes b, 0 if they are equal, and 1 if a follows b.
func Compare(a, b string) int {
	av := parseVersion(a)
	bv := parseVersion(b)
	for i := 0; i < len(av) || i < len(bv); i++ {
		var x, y int
		if i < len(av) {
			x = av[i]
		}
		if i < len(bv) {
			y = bv[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

func parseVersion(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.Split(v, ".")
	nums := make([]int, len(parts))
	for i, part := range parts {
		for _, c := range part {
			if c < '0' || c > '9' {
				break
			}
			nums[i] = nums[i]*10 + int(c-'0')
		}
	}
	return nums
}
