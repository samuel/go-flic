package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/gif"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"samuelks.com/flic"
	"samuelks.com/gifopt"
)

const testdata = "../../testdata"

func decodeGIF(t *testing.T, path string) *gif.GIF {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// checkOnlyFile verifies that no temporary files are left next to path.
func checkOnlyFile(t *testing.T, path string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Errorf("expected only %s, got %v", filepath.Base(path), entries)
	}
}

func TestRun(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.gif")
	if err := run(filepath.Join(testdata, "ship.flc"), out, nil, nil); err != nil {
		t.Fatal(err)
	}
	if g := decodeGIF(t, out); g.Config.Width != 640 || g.Config.Height != 480 {
		t.Errorf("expected 640x480, got %dx%d", g.Config.Width, g.Config.Height)
	}
	checkOnlyFile(t, out)
}

func TestRunDamaged(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.gif")
	err := run(filepath.Join(testdata, "phasers.fli"), out, nil, nil)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("expected io.ErrUnexpectedEOF, got %v", err)
	}
	decodeGIF(t, out)
}

func TestRunMaxPixels(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.gif")
	err := run(filepath.Join(testdata, "ship.flc"), out, &flic.Options{MaxPixels: 1}, nil)
	if !errors.Is(err, flic.ErrPixelLimit) {
		t.Errorf("expected ErrPixelLimit, got %v", err)
	}
	if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected no output, got %v", err)
	}
}

func TestRunGIFOptions(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.gif")
	if err := run(filepath.Join(testdata, "ship.flc"), out, nil, &gifopt.Options{LossyMaxWidth: 160}); err != nil {
		t.Fatal(err)
	}
	if g := decodeGIF(t, out); g.Config.Width != 160 || g.Config.Height != 120 {
		t.Errorf("expected 160x120, got %dx%d", g.Config.Width, g.Config.Height)
	}
}

// TestRunTargetSizeTooSmall verifies that no output is written if it can't be made
// to fit.
func TestRunTargetSizeTooSmall(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.gif")
	err := run(filepath.Join(testdata, "alex.flc"), out, nil, &gifopt.Options{LossyTargetSize: 20})
	if !errors.Is(err, gifopt.ErrTargetSize) {
		t.Errorf("expected ErrTargetSize, got %v", err)
	}
	if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected no output, got %v", err)
	}
}

func TestRunMissingInput(t *testing.T) {
	dir := t.TempDir()
	if err := run(filepath.Join(dir, "none.flc"), filepath.Join(dir, "out.gif"), nil, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("expected fs.ErrNotExist, got %v", err)
	}
}

// TestRunOutputIsInput verifies that the input is never overwritten.
func TestRunOutputIsInput(t *testing.T) {
	want, err := os.ReadFile(filepath.Join(testdata, "alex.flc"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "a.flc")
	//nolint:gosec // The path is in a test directory.
	if err := os.WriteFile(path, want, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(path, path, nil, nil); err == nil {
		t.Error("expected an error")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("the input was changed")
	}
}

func TestRunMinDelay(t *testing.T) {
	var buf bytes.Buffer
	// Two frames that each set the only pixel, 1/70 s apart.
	h := flic.Header{Type: flic.FileTypeFLI, Width: 1, Height: 1, Speed: 1}
	if err := binary.Write(&buf, binary.LittleEndian, &h); err != nil {
		t.Fatal(err)
	}
	for v := range byte(2) {
		buf.Write([]byte{23 + 13, 0, 0, 0, 0xfa, 0xf1, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0})
		buf.Write([]byte{13, 0, 0, 0, byte(flic.ChunkColor256), 0, 1, 0, 1, 1, 255, 255, 255})
		buf.Write([]byte{7, 0, 0, 0, byte(flic.ChunkFLICopy), 0, v})
	}
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.fli"), filepath.Join(dir, "out.gif")
	if err := os.WriteFile(in, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(in, out, nil, nil); err != nil {
		t.Fatal(err)
	}
	g := decodeGIF(t, out)
	if len(g.Delay) != 2 {
		t.Fatalf("expected 2 frames, got %d", len(g.Delay))
	}
	for i, d := range g.Delay {
		if d != minDelay {
			t.Errorf("frame %d: want delay %d, got %d", i, minDelay, d)
		}
	}
}

// TestWriteFileFailure verifies that a failed write keeps the existing file.
func TestWriteFileFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.gif")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	errWrite := errors.New("write failed")
	err := writeFile(path, func(w io.Writer) error {
		if _, err := w.Write([]byte("partial")); err != nil {
			return err
		}
		return errWrite
	})
	if !errors.Is(err, errWrite) {
		t.Errorf("expected the write error, got %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "old" {
		t.Errorf("the existing file was changed to %q", b)
	}
	checkOnlyFile(t, path)
}

// TestWriteFileReplace verifies that replacing a file keeps its permissions and a
// symbolic link to it.
func TestWriteFileReplace(t *testing.T) {
	dir := t.TempDir()
	path, link := filepath.Join(dir, "out.gif"), filepath.Join(dir, "link.gif")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, link); err != nil {
		t.Skip(err)
	}
	err := writeFile(link, func(w io.Writer) error {
		_, err := io.WriteString(w, "new")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "new" {
		t.Errorf("want %q, got %q", "new", b)
	}
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&fs.ModeSymlink == 0 {
		t.Error("the symbolic link was replaced")
	}
	if info, err = os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("want permissions 600, got %o", info.Mode().Perm())
	}
}
