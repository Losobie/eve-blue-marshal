package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	bm "eve-blue-marshal"
)

func TestCommands(t *testing.T) {
	data, err := os.ReadFile("../../testdata/formations.dat")
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"validate", "-"}, {"inspect", "-"}, {"inspect", "-plain", "-"}, {"rewrite", "-version", "0", "-output", "-", "-"}} {
		var out, stderr bytes.Buffer
		if err := run(args, bytes.NewReader(data), &out, &stderr); err != nil {
			t.Fatal(err)
		}
		switch args[0] {
		case "validate":
			if out.String() != "valid\n" {
				t.Fatal(out.String())
			}
		case "inspect":
			if !strings.Contains(out.String(), "Drifter:") {
				t.Fatal("formation missing")
			}
		case "rewrite":
			if _, err := bm.Decode(out.Bytes()); err != nil {
				t.Fatal(err)
			}
		}
	}
}
func TestOutputProtection(t *testing.T) {
	input := filepath.Join(t.TempDir(), "input.dat")
	data := []byte{125, 1, 1}
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"rewrite", "-output", input, input}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("overwrote input")
	}
	got, err := os.ReadFile(input)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("input changed")
	}
	output := filepath.Join(t.TempDir(), "out.dat")
	if err := run([]string{"rewrite", "-output", output, input}, nil, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bm.Decode(got); err != nil {
		t.Fatal(err)
	}
}
func TestInvalidCommands(t *testing.T) {
	for _, args := range [][]string{nil, {"unknown"}, {"inspect"}, {"rewrite", "-"}, {"rewrite", "-version", "256", "-output", "-", "-"}, {"validate", "-"}} {
		if err := run(args, strings.NewReader("bad"), &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
