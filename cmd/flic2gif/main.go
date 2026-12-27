// Command flic2gif converts a FLIC animation (.fli or .flc) to an animated GIF.
//
// Usage:
//
//	flic2gif [options] in.flc
//
// The output defaults to the input name with a .gif extension. If the input is
// damaged, the frames that could be rendered are still written, the error is
// logged, and the exit status is 1. Delays shorter than 20 ms are raised to 20 ms,
// since many viewers play them much slower.
//
// The -O, -concurrency and -lossy-* flags control the size of the output and are the
// same as those of the gifopt command. The output is lossless without -lossy-* flags.
// Run flic2gif -h for all flags.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"samuelks.com/flic"
	"samuelks.com/gifopt"
	"samuelks.com/gifopt/gifoptflag"
)

func main() {
	out := flag.String("o", "", "output file (default: input name with a .gif extension)")
	resync := flag.Bool("resync", false, "skip damaged data instead of stopping at it")
	maxPixels := flag.Int("max-pixels", 0, "stop once the frames would exceed this many pixels in total (0 for no limit)")
	gifFlags := gifoptflag.Register(flag.CommandLine)
	flag.Usage = func() {
		//nolint:errcheck // Nothing to do if usage can't be printed.
		fmt.Fprintf(flag.CommandLine.Output(), "usage: flic2gif [options] in.flc\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	gifOpts, err := gifFlags.Options()
	if err != nil {
		slog.Error("flic2gif", "err", err)
		os.Exit(2)
	}
	in := flag.Arg(0)
	if *out == "" {
		*out = strings.TrimSuffix(in, filepath.Ext(in)) + ".gif"
	}
	if err := run(in, *out, &flic.Options{Resync: *resync, MaxPixels: *maxPixels}, &gifOpts); err != nil {
		slog.Error("flic2gif", "input", in, "err", err)
		os.Exit(1)
	}
}

// minDelay is the shortest frame delay to write, in centiseconds. Many viewers play
// shorter delays at about 100 ms.
const minDelay = 2

func run(in, out string, opts *flic.Options, gifOpts *gifopt.Options) error {
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	//nolint:errcheck // Opened read-only.
	defer f.Close()

	inInfo, err := f.Stat()
	if err != nil {
		return err
	}
	if outInfo, err := os.Stat(out); err == nil && os.SameFile(inInfo, outInfo) {
		return fmt.Errorf("output %s is the input file", out)
	}

	g, renderErr := flic.RenderGIF(f, opts)
	if g == nil {
		return renderErr
	}
	for i, d := range g.Delay {
		g.Delay[i] = max(d, minDelay)
	}
	// OptimizeGIF merges identical frames, so count them first.
	frames := len(g.Image)

	err = writeFile(out, func(w io.Writer) error {
		return gifopt.OptimizeGIF(context.Background(), w, g, gifOpts)
	})
	if err != nil {
		return fmt.Errorf("writing %s: %w", out, err)
	}
	if renderErr != nil {
		return fmt.Errorf("wrote %d frames to %s, but there were errors: %w", frames, out, renderErr)
	}
	return nil
}

// writeFile writes a file through a temporary file in the same directory, so that
// a failure doesn't leave a partial file or destroy an existing one. An existing
// path that isn't a regular file, such as a device, is written directly.
func writeFile(path string, write func(io.Writer) error) error {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		return errors.Join(write(f), f.Close())
	default:
		// Replace the target of a symbolic link, not the link.
		if path, err = filepath.EvalSymlinks(path); err != nil {
			return err
		}
	}

	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid())
	//nolint:gosec // The same permissions as os.Create, which the umask restricts.
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	err = errors.Join(write(f), f.Close())
	if err == nil && info != nil {
		err = os.Chmod(tmp, info.Mode().Perm())
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	return nil
}
