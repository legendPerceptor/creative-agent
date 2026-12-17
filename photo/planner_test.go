package photo

import (
	"fmt"
	"testing"
)

func TestReviewBudget(t *testing.T) {
	m := Manifest{Picks: 5}
	for i := 0; i < 36; i++ {
		for j := 0; j < 5; j++ {
			id := fmt.Sprintf("%d-%d", i, j)
			m.Assets = append(m.Assets, Asset{ID: id, Group: i + 1, SHA256: id})
		}
	}
	m.Assets = append(m.Assets, m.Assets[0])
	for budget := 0; budget <= 500; budget++ {
		q, err := PlanReview(m, budget, true)
		if err != nil {
			t.Fatal(err)
		}
		used := 0
		for _, b := range q.Batches {
			if len(b.IDs) > 12 || len(b.IDs) != b.Cost {
				t.Fatal(b)
			}
			used += b.Cost
		}
		if used != q.Used || used > budget || q.Unexamined < 0 || used < min(5, budget) {
			t.Fatal(q)
		}
	}
	if q, _ := PlanReview(m, 30, false); q.Provider != "human" || q.Used != 0 {
		t.Fatal(q)
	}
}
