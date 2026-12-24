//go:build !windows

package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHomebrewCronUpgrade(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	keg := filepath.Join(root, "Cellar/kronk/0.4.0")
	binary := filepath.Join(keg, "bin/kronk")
	if err := os.MkdirAll(filepath.Dir(binary), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if got := cronBinary(binary); got != binary {
		t.Fatalf("used a missing opt link: %q", got)
	}
	if err := os.Mkdir(filepath.Join(root, "opt"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(keg, filepath.Join(root, "opt/kronk")); err != nil {
		t.Fatal(err)
	}
	stable := filepath.Join(root, "opt/kronk/bin/kronk")
	if got := cronBinary(binary); got != stable {
		t.Fatalf("got %q, want %q", got, stable)
	}

	old := root + "/Cellar/kronk/0.3.0/bin/kronk tick"
	other := "# Keep these\n0 3 * * * " + old + " --dry-run\n* * * * * /other/Cellar/kronk/0.3.0/bin/kronk tick\n"
	before := other + "* * * * * " + old + "\n* * * * * " + binary + " tick\n"
	want := other + "* * * * * " + stable + " tick\n"
	const after = "MAILTO=other@example.com\n"
	want += after
	for _, input := range []string{before + after, want, before + "* * * * * " + stable + " tick\n" + after} {
		if got := updatedCrontab(input, stable); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

func TestSetupUnixCrontabAccess(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "installed")
	t.Setenv("RESULT", path)
	t.Setenv("PATH", dir)
	const fake = `#!/bin/sh
case "$1" in
  -l) echo "$READ_ERROR" >&2; exit 1 ;;
  -) /bin/cat > "$RESULT" ;;
  *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "crontab"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("READ_ERROR", "permission denied")
	if err := setupUnix("/usr/local/bin/kronk"); err == nil {
		t.Fatal("expected a read error")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("unexpected crontab write: %v", err)
	}

	t.Setenv("READ_ERROR", "no crontab for test")
	if err := setupUnix("/usr/local/bin/kronk"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "* * * * * /usr/local/bin/kronk tick\n" {
		t.Fatalf("installed %q: %v", got, err)
	}
}
