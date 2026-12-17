# eve-blue-marshal

A standalone, dependency-free Go library for reading and writing EVE Online's
blue.Marshal settings data. Package name: `bluemarshal`.

This project follows [Carbon's Marshal.cpp](https://github.com/carbonengine/blue/blob/main/src/Marshal.cpp)
and was compared against [blue-marshal-rs](https://github.com/TrueBrain/blue-marshal-rs),
the library used by [EVE Wrench](https://github.com/eve-wrench/eve-wrench-app).
Upstream MIT notices are retained in LICENSE.

```go
import (
    "os"
    bluemarshal "eve-blue-marshal"
)

func renameFormation(input, output string, id int64, name string) error {
    data, err := os.ReadFile(input)
    if err != nil { return err }
    root, err := bluemarshal.Decode(data)
    if err != nil { return err }
    if ui, ok := root.Field("ui"); ok {
        if settings, ok := ui.Field("probescanning.customFormations"); ok {
            // Settings entries are (FILETIME timestamp, value) tuples.
            if settings.Kind == bluemarshal.TY_TUPLE && len(settings.Items) == 2 {
                for _, pair := range settings.Items[1].Pairs {
                    if key, ok := pair.Key.Integer(); ok && key == id {
                        if pair.Value.Kind == bluemarshal.TY_TUPLE && len(pair.Value.Items) > 0 {
                            pair.Value.Items[0] = &bluemarshal.Value{
                                Kind: bluemarshal.TY_UTF8, Text: name,
                            }
                        }
                    }
                }
            }
        }
    }
    encoded, err := bluemarshal.Encode(root)
    if err != nil { return err }
    return os.WriteFile(output, encoded, 0600)
}
```

Use the module path in go.mod when importing a local checkout. The current
module path is `eve-blue-marshal`; change it to the eventual repository URL
before publishing.

`Encode(root)` writes version 1 with an Adler-32 checksum.
`Encode(root, EncodeOptions{Version: 0, Checksum: true})` selects version 0.
An explicitly supplied options struct uses its literal fields (including a
false Checksum). The decoder accepts both versions. Shared pointer identity is
preserved by the writer using reference slots and, for version 0, a trailing map.
Output is semantically equivalent, not necessarily byte-identical to input.

Values retain tuples versus lists, byte strings versus Unicode, ordered dictionary
pairs, arbitrary-size signed Python longs (decimal Text), integers, floats,
booleans, None, globals, instances, callbacks, and reduce/newobj records. Dictionary
wire order is value then key; reduce/newobj dictionary iterators use key then value.
Object records are data only: decoding never imports classes or executes callbacks.
Construct values using the normalized kinds returned by Decode, rather than compact
wire-only tags such as TY_INT8 or TY_TUPLE1. TY_BUFFER represents Python byte strings;
TY_UTF8 represents Unicode. Preserve these distinctions when editing settings.

`ToJSON` exports typed inspection JSON; `ToPlainJSON` provides a lossy view.
`FromJSON` imports typed JSON from `ToJSON`; plain JSON cannot be imported.
Large integers are parsed without a float64 intermediary. Typed JSON expands
shared references and does not preserve dictionary order. Edit the Value tree
directly when reference identity matters.

## Coverage and verification

The ordinary settings types above have read/write support. **This is not yet a
complete implementation of every blue.Marshal type.** Database rows, nested
marshal streams, embedded pickle/pickler payloads, complex numbers, and cyclic
references are unsupported and return errors. Do not use a lossy JSON conversion
to bypass these errors. Full arbitrary-file support requires implementing those
specialized formats and obtaining independent fixtures for them.

Limits: 64 MiB input/output, 256 nesting levels, and one million visited objects.
Invalid UTF-8/UTF-16, unresolved references, malformed lengths, checksum failures,
and trailing data are rejected. The encoder rejects nil children and cycles.

Run `go test ./...` and `go vet ./...`. Tests cover independent WASM-generated
synthetic settings fixtures, both stream versions, checksums, shared identity,
Unicode, integer boundaries, arbitrary-size longs, and exact protocol byte vectors.
The fixture generator in testdata records its upstream oracle and version.
The tests do not launch EVE; live-client acceptance remains to be verified.
Write an edited copy while EVE is closed and retain the original settings file
when performing that integration check.

## Standalone CLI

Download the [latest CLI release](https://github.com/Losobie/eve-blue-marshal/releases/latest)
for Windows, Linux, or macOS (`darwin`). Choose `amd64` for Intel/AMD x64 or
`arm64` for ARM64, including Apple silicon. Extract the archive to run
`bluemarshal help`. Each release includes `SHA256SUMS` for the archives.

Each push to `main` runs tests and vet, then releases the CLI from the pushed
tip as `v0.1.N`. The patch number counts all commits reachable from that tip,
so versions can skip numbers when a push includes multiple commits.

Build or install the command from this checkout:

```sh
go build -o bluemarshal.exe ./cmd/bluemarshal
go install ./cmd/bluemarshal
```

On Linux/macOS, choose `-o bluemarshal` instead. The library remains independently
importable; the command lives under cmd/bluemarshal.

```sh
bluemarshal validate core_char_123.dat
bluemarshal -d core_char_123.dat
bluemarshal -decode -output settings.json core_char_123.dat
bluemarshal -e -output modified.dat settings.json
bluemarshal -encode -output modified-v0.dat -version 0 settings.json
bluemarshal -decode -plain -output inspection.json core_char_123.dat
bluemarshal rewrite -output rewritten.dat core_char_123.dat
bluemarshal rewrite -version 0 -checksum=false -output rewritten-v0.dat core_char_123.dat
```

Flags must precede the input path. Use `-` as the input path for stdin or as the
output path for stdout. `-o` is an alias for `-output`.
Inspection defaults to stdout; binary rewriting requires
an explicit output. Named output files are created exclusively and never replace
existing files, including the input. Errors go to stderr and exit with status 1.
`bluemarshal help` lists all commands.

`-d` and `-decode` select DAT-to-JSON conversion (replacing the old `inspect`
subcommand). `-e` and `-encode` select typed JSON-to-DAT conversion. Both single
and double dashes work. Select exactly one operation. Decode, edit the typed
JSON while retaining its prefixes and wrappers, then encode to a new DAT file.
Encoding requires an explicit output path and defaults to version 1 with a
checksum; `-version` and `-checksum` also configure encoding.

`rewrite` normalizes an existing binary file using the library encoder. Plain
JSON is lossy and cannot be imported. The CLI has the same format coverage as
the library. JSON import is limited to 256 MiB, 256 levels and one million JSON
values; binary input/output remains limited to 64 MiB. Duplicate JSON keys,
invalid type markers and malformed wrappers are rejected.
