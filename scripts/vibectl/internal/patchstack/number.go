package patchstack

import "strconv"

const MaxNumber = 9999

// Number returns the four-digit stack number in name, or zero without a prefix.
func Number(name string) int {
	if len(name) <= 4 || name[4] != '-' {
		return 0
	}
	n, err := strconv.ParseUint(name[:4], 10, 16)
	if err != nil {
		return 0
	}
	return int(n)
}
