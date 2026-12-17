package photo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"math"
	"math/bits"
	"os"
	"path"
	"sort"
	"strings"
)

type Asset struct {
	Source      string  `json:"source"`
	ID          string  `json:"id"`
	Path        string  `json:"path"`
	SHA256      string  `json:"sha256"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Thumb       string  `json:"thumb"`
	ThumbSHA256 string  `json:"thumb_sha256"`
	Metrics     Metrics `json:"metrics"`
	Group       int     `json:"group"`
	Pick        bool    `json:"pick"`
	Rank        int     `json:"rank"`
	signature   signature
}

type Metrics struct {
	Score      float64 `json:"score"`
	Detail     float64 `json:"detail"`
	Luma       float64 `json:"luma"`
	Shadows    float64 `json:"shadows"`
	Highlights float64 `json:"highlights"`
}
type signature struct {
	Hash  uint64
	Tiles [48]int
}
type Skip struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}
type Manifest struct {
	Schema    string  `json:"schema"`
	Revision  string  `json:"revision"`
	Requested int     `json:"requested"`
	Groups    int     `json:"groups"`
	Picks     int     `json:"picks"`
	Assets    []Asset `json:"assets"`
	Skipped   []Skip  `json:"skipped"`
}

func (m Manifest) Find(id string) (Asset, error) {
	for _, a := range m.Assets {
		if a.ID == id {
			return a, nil
		}
	}
	return Asset{}, errors.New("unknown asset")
}
func (m Manifest) revision() string {
	m.Revision = ""
	b, _ := json.Marshal(m)
	return Digest(b)
}

func Parse(b []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return m, err
	}
	if m.Schema != "creative.photos/v1" || m.Revision != m.revision() {
		return m, errors.New("invalid or changed manifest")
	}
	return m, nil
}

func round(v float64) float64 { return math.Round(v*100) / 100 }
func luma(c color.RGBA) int   { return (int(c.R)*54 + int(c.G)*183 + int(c.B)*19) >> 8 }

func analyze(im *image.RGBA) (Metrics, signature) {
	w, h := im.Bounds().Dx(), im.Bounds().Dy()
	var sig signature
	values := make([]int, w*h)
	var sum, low, high float64
	var count [16]int
	var sum9, count9 [72]int
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := im.RGBAAt(x, y)
			v := luma(p)
			values[y*w+x] = v
			k := (y*8/h)*9 + x*9/w
			sum9[k] += v
			count9[k]++
			sum += float64(v)
			if v <= 5 {
				low++
			}
			if v >= 250 {
				high++
			}
			t := (y*4/h)*4 + x*4/w
			count[t]++
			sig.Tiles[3*t] += int(p.R)
			sig.Tiles[3*t+1] += int(p.G)
			sig.Tiles[3*t+2] += int(p.B)
		}
	}
	for i := range sig.Tiles {
		sig.Tiles[i] /= max(1, count[i/3])
	}
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			i := y*9 + x
			sig.Hash <<= 1
			if float64(sum9[i])/float64(max(1, count9[i])) > float64(sum9[i+1])/float64(max(1, count9[i+1]))+1 {
				sig.Hash++
			}
		}
	}
	var energy float64
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			lap := 4*values[i] - values[i-1] - values[i+1] - values[i-w] - values[i+w]
			energy += float64(lap * lap)
		}
	}
	n := float64(w * h)
	low /= n
	high /= n
	mean := sum / n
	detail := math.Sqrt(energy / float64(max(1, (w-2)*(h-2))))
	// Saturating detail avoids giving high-frequency textures unlimited weight.
	score := 45*(1-math.Exp(-detail/14)) + 35*(1-low-high) + 20*(1-math.Abs(mean-127.5)/127.5)
	return Metrics{round(score), round(detail), round(mean), round(100 * low), round(100 * high)}, sig
}

func similar(a, b Asset) bool {
	if a.SHA256 == b.SHA256 {
		return true
	}
	if math.Abs(float64(a.Width)*float64(b.Height)/(float64(b.Width)*float64(a.Height))-1) > 0.04 {
		return false
	}
	if bits.OnesCount64(a.signature.Hash^b.signature.Hash) > 8 {
		return false
	}
	var distance int
	for i, v := range a.signature.Tiles {
		distance += int(math.Abs(float64(v - b.signature.Tiles[i])))
	}
	return distance <= 48*16
}

func rank(m *Manifest) {
	sort.Slice(m.Assets, func(i, j int) bool {
		a, b := m.Assets[i], m.Assets[j]
		if a.Metrics.Score == b.Metrics.Score {
			return a.Path < b.Path
		}
		return a.Metrics.Score > b.Metrics.Score
	})
	var reps []Asset
	for i := range m.Assets {
		a := &m.Assets[i]
		a.Rank = i + 1
		for _, r := range reps {
			if similar(*a, r) {
				a.Group = r.Group
				break
			}
		}
		if a.Group == 0 {
			a.Group = len(reps) + 1
			reps = append(reps, *a)
			if len(reps) <= m.Requested {
				a.Pick = true
				m.Picks++
			}
		}
	}
	m.Groups = len(reps)
}

// Cull walks a trusted user-selected collection. Output names never derive from filenames.
func Cull(ctx context.Context, root *os.Root, top int, write func(string, []byte) error) (Manifest, error) {
	return (*Decoder)(nil).Cull(ctx, root, top, write)
}
func (dcd *Decoder) Cull(ctx context.Context, root *os.Root, top int, write func(string, []byte) error) (Manifest, error) {
	m := Manifest{Schema: "creative.photos/v1", Requested: top, Skipped: []Skip{}}
	if top < 1 || top > 2000 {
		return m, errors.New("top must be 1..2000")
	}
	count := 0
	decoded := map[string]Asset{}
	err := fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		count++
		if count > 5000 {
			return errors.New("limit 5000 files per collection, split the input")
		}
		if !d.Type().IsRegular() {
			m.Skipped = append(m.Skipped, Skip{rel, "non-regular"})
			return nil
		}
		if sourceKind(rel) == "" {
			m.Skipped = append(m.Skipped, Skip{rel, "unsupported format"})
			return nil
		}
		data, sha, err := readAsset(root, rel, "")
		if err != nil {
			m.Skipped = append(m.Skipped, Skip{rel, err.Error()})
			return nil
		}
		key := sourceKind(rel) + ":" + sha
		id := fmt.Sprintf("P%04d", len(m.Assets)+1)
		if same, ok := decoded[key]; ok {
			same.ID = id
			same.Path = rel
			m.Assets = append(m.Assets, same)
			return nil
		}
		source := sourceKind(rel)
		im, err := decodeSource(rel, data)
		if source == "embedded_jpeg" && dcd != nil && (err != nil || max(im.Bounds().Dx(), im.Bounds().Dy()) < 480) {
			raw, e := dcd.render(ctx, data, path.Ext(rel))
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if e == nil {
				im = raw
				source = "libraw"
				err = nil
			} else if err != nil {
				err = e
			}
		}
		if err != nil {
			m.Skipped = append(m.Skipped, Skip{rel, err.Error()})
			return nil
		}
		thumb := Resize(im, 480)
		metrics, sig := analyze(thumb)

		a := Asset{Source: source, ID: id, Path: rel, SHA256: sha, Width: im.Bounds().Dx(), Height: im.Bounds().Dy(),
			Thumb: id + ".jpg", Metrics: metrics, signature: sig}
		b, err := JPEG(thumb, 85)
		if err != nil {
			return err
		}
		a.ThumbSHA256 = Digest(b)
		if err := write(a.Thumb, b); err != nil {
			return err
		}
		decoded[key] = a
		m.Assets = append(m.Assets, a)
		return nil
	})
	if err != nil {
		return m, err
	}
	if len(m.Assets) == 0 {
		return m, fmt.Errorf("no decodable JPEG/PNG or RAW previews (%d skipped)", len(m.Skipped))
	}
	rank(&m)
	m.Revision = m.revision()
	return m, nil
}
