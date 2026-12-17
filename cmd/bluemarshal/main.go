// Command bluemarshal decodes, encodes, validates, and rewrites EVE settings files.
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
  bluemarshal -d|-decode [-plain] [-output FILE] INPUT
  bluemarshal -e|-encode [-version 0|1] [-checksum=true|false] -output FILE INPUT
  bluemarshal validate INPUT
  bluemarshal rewrite [-version 0|1] [-checksum=true|false] -output FILE INPUT

INPUT and output FILE may be - for stdin/stdout. Flags precede INPUT.
-o is an alias for -output.
-d/-decode exports typed JSON; -plain exports lossy inspection JSON.
-e/-encode imports typed JSON and writes DAT. Plain JSON cannot be imported.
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
	command := ""
	parseArgs := args
	if args[0] == "validate" || args[0] == "rewrite" {
		command = args[0]
		parseArgs = args[1:]
	}
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	var plain, decode, encode bool
	var output string
	version := 1
	checksum := true
	fs.BoolVar(&decode, "d", false, "decode DAT to JSON")
	fs.BoolVar(&decode, "decode", false, "decode DAT to JSON")
	fs.BoolVar(&encode, "e", false, "encode typed JSON to DAT")
	fs.BoolVar(&encode, "encode", false, "encode typed JSON to DAT")
	{
		fs.BoolVar(&plain, "plain", false, "export lossy plain JSON")
		fs.StringVar(&output, "output", "", "output path")
		fs.StringVar(&output, "o", "", "output path (alias for -output)")
	}
	{
		fs.IntVar(&version, "version", 1, "wire version (0 or 1)")
		fs.BoolVar(&checksum, "checksum", true, "include Adler-32 checksum")
	}
	if err := fs.Parse(parseArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if decode && encode || command != "" && (decode || encode) {
		return errors.New("select exactly one operation")
	}
	if decode {
		command = "decode"
	}
	if encode {
		command = "encode"
	}
	if command == "" {
		return errors.New("select -d/-decode or -e/-encode (use help)")
	}
	if plain && command != "decode" {
		return errors.New("-plain requires -decode")
	}
	if command == "decode" && output == "" {
		output = "-"
	}
	if fs.NArg() != 1 {
		return errors.New("exactly one input path is required (use help)")
	}
	if (command == "rewrite" || command == "encode") && output == "" {
		return errors.New("binary output requires -output")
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
	limit := int64(bm.MaxFileSize)
	if command == "encode" {
		limit = 256 << 20
	}
	data, err := io.ReadAll(io.LimitReader(input, limit+1))
	if err != nil {
		return err
	}
	var root *bm.Value
	if command == "encode" {
		root, err = bm.FromJSON(data)
	} else {
		root, err = bm.Decode(data)
	}
	if err != nil {
		return err
	}
	if command == "validate" {
		_, err = fmt.Fprintln(stdout, "valid")
		return err
	}
	var out []byte
	if command == "rewrite" || command == "encode" {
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
