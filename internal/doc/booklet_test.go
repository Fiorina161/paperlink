package doc

import (
	"slices"
	"testing"
)

func TestBookletOrder(t *testing.T) {
	var pages []outPage
	for i := 1; i <= 6; i++ {
		pages = append(pages, outPage{page: i})
	}
	var got []int
	for _, p := range bookletOrder(pages) {
		got = append(got, p.page) // 0 is a blank page
	}
	want := []int{0, 1, 2, 0, 6, 3, 4, 5}
	if !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}
