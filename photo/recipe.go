package photo

import (
	"encoding/xml"
	"errors"
	"fmt"
	"math"
)

// Recipe deliberately covers a small set of global controls. It produces a
// settings fragment, not a rendered RAW file or a claim of ACR acceptance.
type Recipe struct {
	Exposure   float64 `json:"exposure"`
	Highlights int     `json:"highlights"`
	Shadows    int     `json:"shadows"`
	Contrast   int     `json:"contrast"`
	Vibrance   int     `json:"vibrance"`
}

func (r Recipe) XMP() ([]byte, error) {
	if math.IsNaN(r.Exposure) || math.Abs(r.Exposure) > 5 {
		return nil, errors.New("exposure outside -5..5")
	}
	for _, n := range []int{r.Highlights, r.Shadows, r.Contrast, r.Vibrance} {
		if n < -100 || n > 100 {
			return nil, errors.New("control outside -100..100")
		}
	}
	b := []byte(fmt.Sprintf(`<x:xmpmeta xmlns:x="adobe:ns:meta/">
  <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
    <rdf:Description rdf:about="" xmlns:crs="http://ns.adobe.com/camera-raw-settings/1.0/"
        crs:Exposure2012="%+.2f" crs:Highlights2012="%+d" crs:Shadows2012="%+d"
        crs:Contrast2012="%+d" crs:Vibrance="%+d" crs:HasSettings="True"/>
  </rdf:RDF>
</x:xmpmeta>
`, r.Exposure, r.Highlights, r.Shadows, r.Contrast, r.Vibrance))
	var x struct{ XMLName xml.Name }
	return b, xml.Unmarshal(b, &x)
}
