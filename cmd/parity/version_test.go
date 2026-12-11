package main

import (
	"bytes"
	"testing"
)

func TestVersionFlag(t *testing.T) {
	old := version
	version = "v9.8.7"
	t.Cleanup(func() { version = old })

	var out, errOut bytes.Buffer
	if code := execute([]string{"--version"}, &out, &errOut); code != exitOK {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	if got := out.String(); got != "parity v9.8.7\n" {
		t.Errorf("output %q, want %q", got, "parity v9.8.7\n")
	}
}
