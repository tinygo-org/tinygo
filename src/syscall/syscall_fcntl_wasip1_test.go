//go:build wasip1

package syscall_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestSetNonblock(t *testing.T) {
	if err := syscall.SetNonblock(-1, true); err != syscall.EBADF {
		t.Fatalf("SetNonblock(-1, true) = %v, want %v", err, syscall.EBADF)
	}

	f, err := os.Create(filepath.Join(t.TempDir(), "nonblock"))
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	defer f.Close()

	fd := int(f.Fd())
	origFlags, err := syscall.Fcntl(fd, syscall.F_GETFL, 0)
	if err != nil {
		t.Fatalf("Fcntl(F_GETFL) failed: %v", err)
	}
	origNonblock := origFlags&syscall.O_NONBLOCK != 0

	if err := syscall.SetNonblock(fd, !origNonblock); err != nil {
		t.Fatalf("SetNonblock(%v) failed: %v", !origNonblock, err)
	}
	gotFlags, err := syscall.Fcntl(fd, syscall.F_GETFL, 0)
	if err != nil {
		t.Fatalf("Fcntl(F_GETFL) failed: %v", err)
	}
	if got := gotFlags&syscall.O_NONBLOCK != 0; got != !origNonblock {
		t.Fatalf("O_NONBLOCK after SetNonblock(%v) = %v, want %v", !origNonblock, got, !origNonblock)
	}

	if err := syscall.SetNonblock(fd, origNonblock); err != nil {
		t.Fatalf("SetNonblock(%v) failed: %v", origNonblock, err)
	}
	gotFlags, err = syscall.Fcntl(fd, syscall.F_GETFL, 0)
	if err != nil {
		t.Fatalf("Fcntl(F_GETFL) failed: %v", err)
	}
	if got := gotFlags&syscall.O_NONBLOCK != 0; got != origNonblock {
		t.Fatalf("O_NONBLOCK after restore(%v) = %v, want %v", origNonblock, got, origNonblock)
	}
}
