// Command parity runs the same scenarios against an old Laravel PHP app and a
// new Laravel Go/Rust app and reports the differences.
package main

import (
	"os"
)

func main() {
	os.Exit(execute(os.Args[1:], os.Stdout, os.Stderr))
}
