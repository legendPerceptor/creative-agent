package photo

import (
	"errors"
	"sort"
)

// ReviewBatch describes an ordered visual comparison, never an aesthetic verdict.
// Exact duplicates consume a single slot. Each batch fits one photo_sheet call.
type ReviewBatch struct {
	Task string   `json:"task"`
	IDs  []string `json:"ids"`
	Cost int      `json:"cost_images"`
}
type Queue struct {
	Revision   string        `json:"revision"`
	Provider   string        `json:"provider"`
	Level      int           `json:"level"`
	Budget     int           `json:"budget"`
	Used       int           `json:"used"`
	Unexamined int           `json:"unique_images_outside_plan"`
	Batches    []ReviewBatch `json:"batches"`
	Fallback   string        `json:"fallback,omitempty"`
}

// PlanReview prioritizes group coverage, then near ties around a proposed pick.
// The host chooses whether the attached agent can receive visual evidence.
func PlanReview(m Manifest, budget int, vision bool) (Queue, error) {
	q := Queue{Revision: m.Revision, Level: 3, Budget: budget, Provider: "agent.vision", Batches: []ReviewBatch{}}
	if budget < 0 || budget > 500 {
		return q, errors.New("review budget must be 0..500 images")
	}
	unique := map[string]bool{}
	var leaders []Asset
	grouped := map[int][]Asset{}
	for _, a := range m.Assets {
		if unique[a.SHA256] {
			continue
		}
		unique[a.SHA256] = true
		if len(grouped[a.Group]) == 0 {
			leaders = append(leaders, a)
		}
		grouped[a.Group] = append(grouped[a.Group], a)
	}
	q.Unexamined = len(unique)
	if !vision || budget == 0 {
		q.Provider = "human"
		q.Fallback = "review.html"
		return q, nil
	}
	// First cover the proposed picks. Additional groups get at least half the
	// remaining slots, so alternate compositions compete with burst variants.
	picks := min(m.Picks, budget, len(leaders))
	limit := min(len(leaders), picks+(budget-picks+1)/2)
	selected := make(map[string]bool)
	add := func(task string, items []Asset) {
		if len(items) == 0 {
			return
		}
		b := ReviewBatch{Task: task}
		for _, a := range items {
			b.IDs = append(b.IDs, a.ID)
			selected[a.ID] = true
		}
		b.Cost = len(items)
		q.Used += b.Cost
		q.Batches = append(q.Batches, b)
	}
	appendPages := func(items []Asset) {
		for len(items) > 0 {
			n := min(12, len(items))
			add("compare_compositions", items[:n])
			items = items[n:]
		}
	}
	appendPages(leaders[:limit])
	var contenders [][]Asset
	for _, a := range leaders[:limit] {
		group := grouped[a.Group]
		if len(group) > 1 {
			contenders = append(contenders, group)
		}
	}
	sort.SliceStable(contenders, func(i, j int) bool {
		a, b := contenders[i], contenders[j]
		return a[0].Metrics.Score-a[1].Metrics.Score < b[0].Metrics.Score-b[1].Metrics.Score
	})
	for _, group := range contenders {
		if budget-q.Used < 2 {
			break
		}
		add("compare_burst", group[:min(4, len(group), budget-q.Used)])
	}
	remaining := budget - q.Used
	if remaining > 0 {
		var extras []Asset
		for _, a := range leaders[limit:] {
			if len(extras) >= remaining {
				break
			}
			extras = append(extras, a)
		}
		appendPages(extras)
	}
	q.Unexamined -= len(selected)
	return q, nil
}
