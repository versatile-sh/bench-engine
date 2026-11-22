// Package bisect finds the first bad element of an ordered range by binary search, under the assumption of asv find that the
// range is monotonic: once a commit is bad, every later one is bad too. It is pure and calls the judge only where it must.
package bisect

import "errors"

// Judge reports whether the element at index i is bad.
type Judge func(i int) (bool, error)

// First returns the index of the first bad element of n, given that the last one (n-1) is bad; it asks the judge about at most
// ceil(log2(n)) elements and never about n-1. A range that is not monotonic gives an element that is bad after a good one, not the first one.
func First(n int, judge Judge) (int, error) {
	if n < 1 {
		return 0, errors.New("an empty range has no bad element")
	}
	lo, hi := 0, n-1
	for lo < hi {
		mid := lo + (hi-lo)/2
		bad, err := judge(mid)
		if err != nil {
			return 0, err
		}
		if bad {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return lo, nil
}
