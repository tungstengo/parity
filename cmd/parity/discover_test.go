package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tungstengo/parity/scenario"
)

// routeList is trimmed from a real `php artisan route:list --json`.
const routeList = `[
 {"domain":null,"method":"GET|HEAD","uri":"\/","name":null,"middleware":["web"]},
 {"domain":null,"method":"GET|HEAD","uri":"_inertia\/devtools\/entries","name":null,"middleware":["web"]},
 {"domain":null,"method":"GET|HEAD","uri":"api\/posts","name":"posts.api","middleware":["web"]},
 {"domain":null,"method":"GET|HEAD","uri":"login","name":"login","middleware":["web","guest"]},
 {"domain":null,"method":"POST","uri":"login","name":null,"middleware":["web","guest"]},
 {"domain":null,"method":"GET|HEAD","uri":"posts","name":null,"middleware":["web","auth"]},
 {"domain":null,"method":"GET|HEAD","uri":"posts\/{post}","name":null,"middleware":["web"]},
 {"domain":"admin.example.com","method":"GET|HEAD","uri":"dashboard","name":null,"middleware":["web"]},
 {"domain":null,"method":"GET|HEAD","uri":"telescope\/requests","name":null,"middleware":["web"]},
 {"domain":null,"method":"GET|HEAD","uri":"up","name":null,"middleware":[]}
]`

func TestDiscoverWritesSmokeScenario(t *testing.T) {
	dir := t.TempDir()
	from, out := filepath.Join(dir, "routes.json"), filepath.Join(dir, "scenarios", "routes.yaml")
	if err := os.WriteFile(from, []byte(routeList), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	if code := execute([]string{"discover", "--from", from, "-o", out}, &stdout, &stderr); code != exitOK {
		t.Fatalf("discover exited %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "5 of 10 routes") {
		t.Errorf("stdout = %q", stdout.String())
	}

	sc, err := scenario.Load(out)
	if err != nil {
		t.Fatalf("written scenario does not load: %v", err)
	}
	var got []string
	for _, s := range sc.Steps {
		got = append(got, s.Get)
	}
	want := []string{"/", "/api/posts", "/login", "/posts", "/up"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("steps = %v, want %v", got, want)
	}

	data, _ := os.ReadFile(out)
	for _, note := range []string{`- get: "/posts"    # needs login`, `- get: "/login"    # login`} {
		if !strings.Contains(string(data), note) {
			t.Errorf("scenario lacks %q:\n%s", note, data)
		}
	}

	// A second run keeps the file unless told otherwise...
	if code := execute([]string{"discover", "--from", from, "-o", out}, &stdout, &stderr); code != exitError {
		t.Errorf("discover over an existing file exited %d, want %d", code, exitError)
	}
	if code := execute([]string{"discover", "--from", from, "-o", out, "--force"}, &stdout, &stderr); code != exitOK {
		t.Errorf("discover --force exited %d", code)
	}
}
