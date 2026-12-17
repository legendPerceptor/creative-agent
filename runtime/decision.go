package runtime

import (
	"bytes"
	"encoding/json"
	"errors"
)

// DecideJSON is a portable simulation interface. It never dispatches an action.
func DecideJSON(b []byte) (any, error) {
	var q struct {
		Request     *Request     `json:"request"`
		Facts       *Facts       `json:"facts"`
		Observation *Observation `json:"observation"`
	}
	if len(b) > 65536 || !json.Valid(b) {
		return nil, errors.New("invalid decision JSON")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&q); err != nil {
		return nil, err
	}
	if q.Observation != nil && q.Request == nil && q.Facts == nil {
		s, l, e := Next(*q.Observation)
		return map[string]any{"step": s, "observe": l}, e
	}
	if q.Observation == nil && q.Facts != nil && q.Request != nil {
		return Route(*q.Request, *q.Facts)
	}
	return nil, errors.New("provide request and facts, or observation")
}
