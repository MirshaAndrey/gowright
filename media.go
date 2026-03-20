package gowright

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// ============================================================================
// Video recording (frame-based)
// ============================================================================

// Recording captures page screenshots at regular intervals.
// Combine the saved frames with ffmpeg to produce a video:
//
//	ffmpeg -r 10 -i frame_%04d.png -c:v libx264 -pix_fmt yuv420p output.mp4
type Recording struct {
	dir    string
	cancel context.CancelFunc
	wg     sync.WaitGroup
	mu     sync.Mutex
	frames []string
	err    error
}

// StartRecording begins capturing frames at ~10 fps into dir.
// Call Stop() to finish recording.
//
//	rec, _ := page.StartRecording("testdata/recordings/login")
//	page.FillLoginForm(...)
//	rec.Stop()
//	// frames are in testdata/recordings/login/frame_0001.png …
func (p *Page) StartRecording(dir string) (*Recording, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("gowright: StartRecording: mkdir: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	r := &Recording{dir: dir, cancel: cancel}

	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		ticker := time.NewTicker(100 * time.Millisecond) // 10 fps
		defer ticker.Stop()
		frame := 0
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				var buf []byte
				if err := chromedp.Run(p.ctx, chromedp.CaptureScreenshot(&buf)); err != nil {
					r.mu.Lock()
					r.err = err
					r.mu.Unlock()
					return
				}
				path := filepath.Join(dir, fmt.Sprintf("frame_%04d.png", frame))
				if err := os.WriteFile(path, buf, 0o644); err == nil {
					r.mu.Lock()
					r.frames = append(r.frames, path)
					r.mu.Unlock()
				}
				frame++
			}
		}
	}()

	return r, nil
}

// Stop ends the recording and waits for all frames to flush.
// Returns the list of saved frame paths.
func (r *Recording) Stop() ([]string, error) {
	r.cancel()
	r.wg.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.frames, r.err
}

// FrameCount returns how many frames have been captured so far.
func (r *Recording) FrameCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.frames)
}

// ============================================================================
// Element screenshot
// ============================================================================

// Screenshot captures a PNG of this specific element (clipped to its
// bounding box) and writes it to path.
//
//	page.Locator(".hero-banner").Screenshot("testdata/hero.png")
func (l *Locator) Screenshot(path string) error {
	// Read bounding box via JS, then use chromedp.Screenshot with a clip rect.
	var x, y, w, h float64
	expr := fmt.Sprintf(`
		(function(){
			const r = (%s).getBoundingClientRect();
			return [r.left, r.top, r.width, r.height];
		})()
	`, l.jsNode())

	var coords []float64
	if err := l.page.run(
		chromedp.WaitReady(l.sel(), chromedp.ByQuery),
		chromedp.Evaluate(expr, &coords),
	); err != nil {
		return fmt.Errorf("gowright: Locator.Screenshot: get bounds: %w", err)
	}
	if len(coords) < 4 {
		return fmt.Errorf("gowright: Locator.Screenshot: could not read bounding rect")
	}
	x, y, w, h = coords[0], coords[1], coords[2], coords[3]

	var fullBuf []byte
	if err := l.page.run(chromedp.CaptureScreenshot(&fullBuf)); err != nil {
		return fmt.Errorf("gowright: Locator.Screenshot: capture: %w", err)
	}

	// Crop the full screenshot to the element bounds.
	full, err := png.Decode(bytesReader(fullBuf))
	if err != nil {
		return fmt.Errorf("gowright: Locator.Screenshot: decode: %w", err)
	}

	rect := image.Rect(int(x), int(y), int(x+w), int(y+h))
	cropped := image.NewNRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(cropped, cropped.Bounds(), full, rect.Min, draw.Src)

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("gowright: Locator.Screenshot: create file: %w", err)
	}
	defer f.Close()
	return png.Encode(f, cropped)
}

// bytesReader wraps a []byte in an io.Reader without importing "bytes" here.
type bytesReaderImpl struct{ data []byte; pos int }
func (r *bytesReaderImpl) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, fmt.Errorf("EOF")
	}
	n := copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}
func bytesReader(data []byte) *bytesReaderImpl { return &bytesReaderImpl{data: data} }

// ============================================================================
// Visual diff
// ============================================================================

// DiffResult holds the outcome of a visual comparison.
type DiffResult struct {
	// DiffPercent is the percentage of pixels that differ (0.0 – 100.0).
	DiffPercent float64

	// DiffPixels is the raw count of differing pixels.
	DiffPixels int

	// TotalPixels is the total number of pixels compared.
	TotalPixels int

	// DiffImage is an NRGBA image highlighting the differences in red.
	// Nil if images have different dimensions.
	DiffImage *image.NRGBA
}

// VisualDiff compares two PNG files pixel by pixel and returns a DiffResult.
// Pixels are considered different if the combined channel delta exceeds threshold
// (0 = exact match, 10 = typical anti-aliasing tolerance).
//
//	result, err := gowright.VisualDiff("baseline.png", "current.png", 10)
//	if result.DiffPercent > 0.5 {
//	    t.Fatalf("screenshot diff: %.2f%%", result.DiffPercent)
//	}
func VisualDiff(baselinePath, currentPath string, threshold uint8) (*DiffResult, error) {
	load := func(path string) (image.Image, error) {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			return nil, fmt.Errorf("gowright: VisualDiff: decode %q: %w", path, err)
		}
		return img, nil
	}

	base, err := load(baselinePath)
	if err != nil {
		return nil, err
	}
	curr, err := load(currentPath)
	if err != nil {
		return nil, err
	}

	b1 := base.Bounds()
	b2 := curr.Bounds()
	if b1 != b2 {
		return &DiffResult{
			DiffPercent: 100,
			TotalPixels: b1.Dx() * b1.Dy(),
			DiffPixels:  b1.Dx() * b1.Dy(),
		}, fmt.Errorf("gowright: VisualDiff: dimension mismatch %v vs %v", b1, b2)
	}

	diff := image.NewNRGBA(b1)
	draw.Draw(diff, diff.Bounds(), base, b1.Min, draw.Src)

	diffPixels := 0
	total := b1.Dx() * b1.Dy()

	for y := b1.Min.Y; y < b1.Max.Y; y++ {
		for x := b1.Min.X; x < b1.Max.X; x++ {
			r1, g1, b1c, a1 := base.At(x, y).RGBA()
			r2, g2, b2c, a2 := curr.At(x, y).RGBA()

			delta := math.Abs(float64(r1>>8)-float64(r2>>8)) +
				math.Abs(float64(g1>>8)-float64(g2>>8)) +
				math.Abs(float64(b1c>>8)-float64(b2c>>8)) +
				math.Abs(float64(a1>>8)-float64(a2>>8))

			if delta/4 > float64(threshold) {
				diffPixels++
				diff.Set(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 200})
			}
		}
	}

	return &DiffResult{
		DiffPercent: float64(diffPixels) / float64(total) * 100,
		DiffPixels:  diffPixels,
		TotalPixels: total,
		DiffImage:   diff,
	}, nil
}

// SaveDiffImage writes the diff image to a PNG file.
func (r *DiffResult) SaveDiffImage(path string) error {
	if r.DiffImage == nil {
		return fmt.Errorf("gowright: SaveDiffImage: no diff image (check for dimension mismatch)")
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, r.DiffImage)
}

// ============================================================================
// Snapshot testing
// ============================================================================

// SnapshotOptions configures snapshot comparison behaviour.
type SnapshotOptions struct {
	// Threshold is the maximum allowed DiffPercent before the test fails (default: 0.1%).
	Threshold float64

	// PixelThreshold is passed to VisualDiff to tolerate anti-aliasing (default: 10).
	PixelThreshold uint8

	// Dir is the directory where snapshots are stored (default: "testdata/snapshots").
	Dir string

	// Update when true, always saves a new baseline instead of comparing.
	// Controlled by the GOWRIGHT_UPDATE_SNAPSHOTS=true environment variable.
	Update bool
}

// SnapshotMatch takes a full-page screenshot and compares it against a saved
// baseline. On the first run (no baseline), it saves the screenshot as the
// baseline and the test passes. On subsequent runs it fails if DiffPercent
// exceeds opts.Threshold.
//
// Set GOWRIGHT_UPDATE_SNAPSHOTS=true to regenerate all baselines.
//
//	gowright.SnapshotMatch(t, "home-page", page)
//	gowright.SnapshotMatch(t, "home-page", page, gowright.SnapshotOptions{Threshold: 0.5})
func SnapshotMatch(t testing.TB, name string, page *Page, opts ...SnapshotOptions) {
	t.Helper()

	o := SnapshotOptions{
		Threshold:      0.1,
		PixelThreshold: 10,
		Dir:            "testdata/snapshots",
	}
	if len(opts) > 0 {
		if opts[0].Threshold > 0 {
			o.Threshold = opts[0].Threshold
		}
		if opts[0].PixelThreshold > 0 {
			o.PixelThreshold = opts[0].PixelThreshold
		}
		if opts[0].Dir != "" {
			o.Dir = opts[0].Dir
		}
		o.Update = opts[0].Update
	}

	if os.Getenv("GOWRIGHT_UPDATE_SNAPSHOTS") == "true" {
		o.Update = true
	}

	if err := os.MkdirAll(o.Dir, 0o755); err != nil {
		t.Fatalf("gowright: SnapshotMatch: mkdir: %v", err)
	}

	baseline := filepath.Join(o.Dir, name+".png")
	current := filepath.Join(o.Dir, name+".current.png")
	diffPath := filepath.Join(o.Dir, name+".diff.png")

	if err := page.Screenshot(current, ScreenshotOptions{FullPage: true}); err != nil {
		t.Fatalf("gowright: SnapshotMatch: screenshot: %v", err)
	}

	if o.Update {
		if err := os.Rename(current, baseline); err != nil {
			t.Fatalf("gowright: SnapshotMatch: update baseline: %v", err)
		}
		t.Logf("gowright: SnapshotMatch: baseline updated → %s", baseline)
		return
	}

	if _, err := os.Stat(baseline); os.IsNotExist(err) {
		if err := os.Rename(current, baseline); err != nil {
			t.Fatalf("gowright: SnapshotMatch: save baseline: %v", err)
		}
		t.Logf("gowright: SnapshotMatch: baseline created → %s", baseline)
		return
	}

	result, err := VisualDiff(baseline, current, o.PixelThreshold)
	if err != nil {
		t.Fatalf("gowright: SnapshotMatch: diff: %v", err)
	}

	if result.DiffPercent > o.Threshold {
		_ = result.SaveDiffImage(diffPath)
		t.Fatalf(
			"gowright: SnapshotMatch %q: diff %.4f%% exceeds threshold %.4f%% (%d/%d pixels)\n  diff image → %s\n  current   → %s",
			name, result.DiffPercent, o.Threshold, result.DiffPixels, result.TotalPixels,
			diffPath, current,
		)
	}

	// Clean up temp file on success.
	_ = os.Remove(current)
}
