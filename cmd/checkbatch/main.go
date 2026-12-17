// Command checkbatch is a repeatable benchmark of the complete local culling path.
// Creation of synthetic files is excluded from the measured interval.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"creative-runtime/internal/agent"
	"creative-runtime/internal/fixtures"
	"creative-runtime/photo"
)

func run() error {
	n := flag.Int("n", 500, "number of unique synthetic inputs")
	w := flag.Int("w", 900, "width")
	h := flag.Int("h", 600, "height")
	flag.Parse()
	if *n < 1 || *n > 500 || *w < 32 || *w > 10000 || *h < 32 || *h > 10000 || int64(*n)*int64(*w)*int64(*h) > 400_000_000 {
		return fmt.Errorf("test limit 500 files and 400 million total pixels")
	}
	tmp, err := os.MkdirTemp("", "creative-batch-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	input := filepath.Join(tmp, "input")
	if err := os.Mkdir(input, 0700); err != nil {
		return err
	}
	distinct := map[string]bool{}
	for i := 0; i < *n; i++ {
		b, err := photo.JPEG(fixtures.Scene(i, 0, *w, *h), 92)
		if err != nil {
			return err
		}
		distinct[photo.Digest(b)] = true
		if err = os.WriteFile(filepath.Join(input, fmt.Sprintf("%04d.jpg", i)), b, 0600); err != nil {
			return err
		}
	}
	if len(distinct) != *n {
		return fmt.Errorf("fixture collision")
	}
	host, err := agent.Open(input, filepath.Join(tmp, "work"))
	if err != nil {
		return err
	}
	defer host.Close()
	start := time.Now()
	st, err := host.Cull(context.Background(), "benchmark", 30)
	elapsed := time.Since(start)
	if err != nil {
		return err
	}
	if st.State != "verified" {
		return fmt.Errorf("job failed: %s", st.Message)
	}
	_, m, err := host.Collection("benchmark")
	if err != nil {
		return err
	}
	if len(m.Assets) != *n {
		return fmt.Errorf("incomplete collection")
	}
	fmt.Printf("%d distinct synthetic JPEGs %dx%d, %d groups, %d picks, %.2f s\n", *n, *w, *h, m.Groups, m.Picks, elapsed.Seconds())
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
