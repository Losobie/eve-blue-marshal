// Command bluemarshal inspects, validates, and rewrites EVE settings files.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	bm "eve-blue-marshal"
)

const usage = `Usage:
  bluemarshal inspect [-plain] [-output FILE] INPUT
  bluemarshal validate INPUT
  bluemarshal rewrite [-version 0|1] [-checksum=true|false] -output FILE INPUT

INPUT and output FILE may be - for stdin/stdout. Flags precede INPUT.
inspect exports typed JSON by default; -plain exports lossy inspection JSON.
rewrite decodes and re-encodes binary data; it does not import JSON.
Output files must not already exist. Rewrite defaults to version 1 with checksum.
`

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "bluemarshal:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return errors.New("a command is required")
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, usage)
		return nil
	}
	command := args[0]
	if command != "inspect" && command != "validate" && command != "rewrite" {
		return fmt.Errorf("unknown command %q (use help)", command)
	}
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	var plain bool
	var output string
	version := 1
	checksum := true
	if command == "inspect" {
		fs.BoolVar(&plain, "plain", false, "export lossy plain JSON")
		fs.StringVar(&output, "output", "-", "output JSON path")
	}
	if command == "rewrite" {
		fs.IntVar(&version, "version", 1, "wire version (0 or 1)")
		fs.BoolVar(&checksum, "checksum", true, "include Adler-32 checksum")
		fs.StringVar(&output, "output", "", "output binary path (required)")
	}
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("exactly one input path is required (use help)")
	}
	if command == "rewrite" && output == "" {
		return errors.New("rewrite requires -output")
	}
	if version < 0 || version > 1 {
		return errors.New("version must be 0 or 1")
	}
	input := stdin
	if fs.Arg(0) != "-" {
		f, err := os.Open(fs.Arg(0))
		if err != nil {
			return err
		}
		defer f.Close()
		input = f
	}
	data, err := io.ReadAll(io.LimitReader(input, bm.MaxFileSize+1))
	if err != nil {
		return err
	}
	root, err := bm.Decode(data)
	if err != nil {
		return err
	}
	if command == "validate" {
		_, err = fmt.Fprintln(stdout, "valid")
		return err
	}
	var out []byte
	if command == "rewrite" {
		out, err = bm.Encode(root, bm.EncodeOptions{Version: byte(version), Checksum: checksum})
	} else {
		var value any
		if plain {
			value, err = bm.ToPlainJSON(root)
		} else {
			value, err = bm.ToJSON(root)
		}
		if err == nil {
			out, err = json.MarshalIndent(value, "", "  ")
			out = append(out, '\n')
		}
	}
	if err != nil {
		return err
	}
	if output == "-" {
		return writeAll(stdout, out)
	}
	// Exclusive creation protects both input and existing output files.
	f, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	err = writeAll(f, out)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func writeAll(w io.Writer, b []byte) error {
	n, err := w.Write(b)
	if err == nil && n != len(b) {
		return io.ErrShortWrite
	}
	return err
}
