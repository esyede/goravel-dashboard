package views

import "fmt"

// Masonry markup: <div class="masonry" data-masonry> with two
// .masonry-column children holding the items; every item carries
// data-order (its place in reading order) and style={ masonryOrder(i) },
// which orders the single column on small screens.

func masonryOrder(index int) string {
	return fmt.Sprintf("order:%d", index)
}

// masonrySplit deals items of the given heights over two columns so the
// taller column is as short as possible; each column keeps the items'
// order. Returns the column (0 or 1) of every item. The same search runs in
// app.js with measured heights (layoutMasonry); a page has a handful of
// boxes, so trying every split is cheap.
func masonrySplit(heights []int) []int {
	n := len(heights)
	columns := make([]int, n)
	if n < 2 || n > 16 {
		return columns
	}
	best, bestMask := -1, 0
	// Item 0 stays left: the mirrored split is the same layout.
	for mask := 0; mask < 1<<(n-1); mask++ {
		var left, right int
		for i, height := range heights {
			if i > 0 && mask&(1<<(i-1)) != 0 {
				right += height
			} else {
				left += height
			}
		}
		if taller := max(left, right); best < 0 || taller < best {
			best, bestMask = taller, mask
		}
	}
	for i := 1; i < n; i++ {
		if bestMask&(1<<(i-1)) != 0 {
			columns[i] = 1
		}
	}

	return columns
}
