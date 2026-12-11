// Package demobugs switches on three deliberate porting mistakes, so the
// parity example can show that each one is caught. It reads the environment
// directly because it exists only for that demonstration...
package demobugs

import "os"

// Enabled reports whether PARITY_DEMO_BUGS=1. When it is:
//
//  1. /api/posts lists posts newest first (JSON body difference)
//  2. creating a post redirects to /posts?created=1 (redirect difference)
//  3. logging in marks the user's email as verified (database difference)
func Enabled() bool {
	return os.Getenv("PARITY_DEMO_BUGS") == "1"
}
