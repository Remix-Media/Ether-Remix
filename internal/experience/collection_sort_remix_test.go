package experience

import (
	"github.com/braedonsaunders/ether/internal/core"
	"github.com/braedonsaunders/ether/internal/frontend"
	"testing"
)

func TestRemixCollectionMissingDatesLast(t *testing.T) {
	for _, desc := range []bool{false, true} {
		titles := []core.Title{{}, {LastViewedSortAt: 10}, {LastViewedSortAt: 20}, {}}
		SortBrowseTimes(titles, frontend.ItemQuery{Sort: core.SortLastViewed, Desc: desc})
		if titles[2].LastViewedSortAt != 0 || titles[3].LastViewedSortAt != 0 || (titles[0].LastViewedSortAt > titles[1].LastViewedSortAt) != desc {
			t.Errorf("wrong lastViewed order for desc=%v", desc)
		}
	}
}
