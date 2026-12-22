//go:build linux || darwin

package writers

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"golang.org/x/sys/unix"
)

func mutex(t *testing.T) (*Guard, *os.File) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "publication.lock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return &Guard{Path: path, Required: true}, f
}

func TestDeploymentExcludesWritersAndReleasePreservesMutex(t *testing.T) {
	g, receiver := mutex(t)
	before, _ := os.Stat(g.Path)
	if err := unix.Flock(int(receiver.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if _, _, err := g.Acquire(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("writer entered deployment mutex: %v", err)
	}
	unix.Flock(int(receiver.Fd()), unix.LOCK_UN)
	ctx, release, err := g.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_, nested, err := g.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	nested()
	if err := unix.Flock(int(receiver.Fd()), unix.LOCK_EX|unix.LOCK_NB); !errors.Is(err, unix.EWOULDBLOCK) {
		t.Fatalf("nested operation released outer writer mutex: %v", err)
	}
	release()
	release()
	if err := unix.Flock(int(receiver.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if _, _, err := g.Acquire(ctx); !errors.Is(err, ErrBusy) {
		t.Fatalf("expired context lease bypassed deployment: %v", err)
	}
	after, _ := os.Stat(g.Path)
	if !os.SameFile(before, after) || after.Mode().Perm() != 0o600 {
		t.Fatal("writer replaced or changed the mutex")
	}
}

func TestMissingUntrustedOrHeldMutexFailsClosed(t *testing.T) {
	for _, scenario := range []string{"missing", "symlink", "hardlink", "directory", "writable", "hold", "dangling-hold", "inherited-other-file", "inherited-invalid"} {
		t.Run(scenario, func(t *testing.T) {
			g, _ := mutex(t)
			switch scenario {
			case "missing":
				os.Remove(g.Path)
			case "symlink":
				os.Rename(g.Path, g.Path+".real")
				os.Symlink(g.Path+".real", g.Path)
			case "hardlink":
				os.Link(g.Path, g.Path+".link")
			case "directory":
				os.Remove(g.Path)
				os.Mkdir(g.Path, 0o700)
			case "writable":
				os.Chmod(g.Path, 0o666)
			case "hold":
				os.WriteFile(filepath.Join(filepath.Dir(g.Path), "deployment-maintenance.json"), nil, 0o600)
			case "dangling-hold":
				os.Symlink("missing", filepath.Join(filepath.Dir(g.Path), "deployment-maintenance.json"))
			case "inherited-other-file":
				_, other := mutex(t)
				g.InheritedFD = strconv.Itoa(int(other.Fd()))
			case "inherited-invalid":
				g.InheritedFD = "2"
			}
			_, _, err := g.Acquire(context.Background())
			if err == nil {
				t.Fatal("untrusted or held mutex accepted")
			}
			if scenario == "missing" {
				if _, err := os.Lstat(g.Path); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("missing mutex was created")
				}
			}
		})
	}
}

func TestProductionRequiresConfigurationAndCancellationDoesNotLock(t *testing.T) {
	g := &Guard{Required: true}
	if _, _, err := g.Acquire(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	g, receiver := mutex(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := g.Acquire(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := unix.Flock(int(receiver.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal("cancelled writer retained the mutex")
	}
}

func TestCrossProcessContentionAndInheritedLock(t *testing.T) {
	g, f := mutex(t)
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	for _, inherited := range []bool{false, true} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestWriterChild$")
		cmd.Env = append(os.Environ(), "WRITER_TEST_PATH="+g.Path, "WRITER_TEST_INHERITED="+strconv.FormatBool(inherited))
		if inherited {
			cmd.ExtraFiles = []*os.File{f}
		}
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("child inherited=%v: %s %v", inherited, output, err)
		}
	}
	if _, release, err := g.Acquire(context.Background()); err != nil {
		t.Fatalf("inherited command did not release the shared lock: %v", err)
	} else {
		release()
	}
}

func TestWriterChild(t *testing.T) {
	path := os.Getenv("WRITER_TEST_PATH")
	if path == "" {
		return
	}
	g := &Guard{Path: path, Required: true}
	if os.Getenv("WRITER_TEST_INHERITED") == "true" {
		g.InheritedFD = "3"
		_, release, err := g.Acquire(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := g.Acquire(context.Background()); !errors.Is(err, ErrBusy) {
			t.Fatal("independent operation reused an active inherited lease")
		}
		release()
	} else if _, _, err := g.Acquire(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("independent process entered held mutex: %v", err)
	}
}
