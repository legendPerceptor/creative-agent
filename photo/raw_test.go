package photo

import (
	"encoding/binary"
	"image"
	"testing"
)

func syntheticTIFF(o binary.ByteOrder, jpg []byte) []byte {
	b := make([]byte, 50)
	copy(b, "II")
	if o == binary.BigEndian {
		copy(b, "MM")
	}
	o.PutUint16(b[2:], 42)
	o.PutUint32(b[4:], 8)
	o.PutUint16(b[8:], 3)
	for i, tag := range []uint16{274, 513, 514} {
		e := b[10+i*12:]
		o.PutUint16(e, tag)
		o.PutUint16(e[2:], 4)
		o.PutUint32(e[4:], 1)
		o.PutUint32(e[8:], []uint32{6, 50, uint32(len(jpg))}[i])
	}
	return append(b, jpg...)
}
func TestRaw(t *testing.T) {
	b, err := JPEG(image.NewRGBA(image.Rect(0, 0, 30, 20)), 90)
	if err != nil {
		t.Fatal(err)
	}
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		data := syntheticTIFF(order, b)
		img, err := rawPreview(data)
		if err != nil || img.Bounds() != image.Rect(0, 0, 20, 30) {
			t.Fatal(err)
		}
		order.PutUint32(data[30:], 0xffffffff)
		if _, err := rawPreview(data); err == nil {
			t.Fatal("invalid preview offset")
		}
	}
}
func FuzzRawPreview(f *testing.F) {
	f.Add(syntheticTIFF(binary.LittleEndian, []byte("bad")))
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = rawPreview(b) })
}
