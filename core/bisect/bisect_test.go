package bisect_test

import (
	"errors"
	"testing"

	"github.com/versatile-sh/bench-engine/core/bisect"
)

func TestFirstFindsTheBoundaryOfAMonotonicRangeInLogarithmicSteps(t *testing.T) {
	for n := 1; n <= 40; n++ {
		for first := 0; first < n; first++ {
			asked := 0
			got, err := bisect.First(n, func(i int) (bool, error) {
				asked++
				if i == n-1 {
					t.Fatalf("n=%d first=%d: the last element is known bad and must not be asked", n, first)
				}
				return i >= first, nil
			})
			if err != nil || got != first {
				t.Fatalf("n=%d first=%d: got %d, %v", n, first, got, err)
			}
			if limit := bits(n); asked > limit {
				t.Fatalf("n=%d first=%d: asked %d times, more than ceil(log2 n) = %d", n, first, asked, limit)
			}
		}
	}
}

func bits(n int) int {
	b := 0
	for 1<<b < n {
		b++
	}
	return b
}

func TestFirstStopsOnAJudgeError(t *testing.T) {
	boom := errors.New("build failed")
	if _, err := bisect.First(8, func(int) (bool, error) { return false, boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if _, err := bisect.First(0, nil); err == nil {
		t.Fatal("an empty range must be an error")
	}
}

func TestFirstOnANonMonotonicRangeStillReturnsABadElementAfterAGoodOne(t *testing.T) {
	bad := map[int]bool{2: true, 4: true, 5: true, 6: true, 7: true}
	got, err := bisect.First(8, func(i int) (bool, error) { return bad[i], nil })
	if err != nil || !bad[got] || (got > 0 && bad[got-1]) {
		t.Fatalf("got %d, %v", got, err)
	}
}
