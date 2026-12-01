package server

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Relative socket paths keep every test under the 104-byte sun_path limit of macOS whatever the temp dir is.
func inTempDir(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
}

func TestListenModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes do not apply on Windows; the directory ACL guards the socket")
	}
	inTempDir(t)
	if err := os.MkdirAll("data/run", 0o755); err != nil { //nolint:gosec // G301: a too-open directory that Listen must tighten
		t.Fatal(err)
	}
	path := SocketPath("data")
	l, err := Listen(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	for p, want := range map[string]fs.FileMode{filepath.Dir(path): fs.ModeDir | 0o700, path: fs.ModeSocket | 0o600} {
		info, err := os.Lstat(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode() & (fs.ModeType | fs.ModePerm); got != want {
			t.Errorf("%s: %v, want %v", p, got, want)
		}
	}
}

func TestListenDoesNotChangeAnExistingForeignDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes do not apply on Windows")
	}
	inTempDir(t)
	if err := os.Mkdir("home", 0o755); err != nil { //nolint:gosec // G301: an open directory Listen must leave alone
		t.Fatal(err)
	}
	if err := os.Chmod("home", 0o755); err != nil { //nolint:gosec // G302: as above, whatever the umask
		t.Fatal(err)
	}
	if _, err := Listen(t.Context(), filepath.Join("home", "x.sock")); err == nil {
		t.Fatal("Listen accepted a 0755 directory it did not create")
	}
	info, err := os.Stat("home")
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o755 {
		t.Errorf("directory mode changed to %v", got)
	}
	if err := os.Chmod("home", 0o700); err != nil { //nolint:gosec // G302: a directory needs the execute bit
		t.Fatal(err)
	}
	l, err := Listen(t.Context(), filepath.Join("home", "x.sock"))
	if err != nil {
		t.Fatalf("a private existing directory must be accepted: %v", err)
	}
	_ = l.Close()
}

func TestListenReplacesStaleSocketAndRefusesLiveOne(t *testing.T) {
	inTempDir(t)
	path := SocketPath("data")
	l, err := Listen(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(t.Context(), path); !errors.Is(err, ErrSocketInUse) {
		t.Fatalf("second Listen on a live socket: %v", err)
	}
	// A daemon that died leaves its socket file behind.
	ul, ok := l.(*net.UnixListener)
	if !ok {
		t.Fatalf("%T", l)
	}
	ul.SetUnlinkOnClose(false)
	_ = l.Close()
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("stale socket missing: %v", err)
	}
	l2, err := Listen(t.Context(), path)
	if err != nil {
		t.Fatalf("Listen over a stale socket: %v", err)
	}
	_ = l2.Close()
}

func TestListenRefusesANonSocket(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reports no socket file type")
	}
	inTempDir(t)
	path := SocketPath("data")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(t.Context(), path); err == nil {
		t.Fatal("Listen replaced a regular file")
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: the test's own file
	if err != nil || string(data) != "keep me" {
		t.Fatalf("the file was touched: %q %v", data, err)
	}
}

func TestCheckPeerUID(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no peer credentials on Windows")
	}
	inTempDir(t)
	l, err := Listen(t.Context(), SocketPath("data"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			close(accepted)
			return
		}
		accepted <- c
	}()
	var d net.Dialer
	client, err := d.DialContext(t.Context(), "unix", SocketPath("data"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	server, ok := <-accepted
	if !ok {
		t.Fatal("accept failed")
	}
	defer func() { _ = server.Close() }()
	if err := CheckPeerUID(server); err != nil {
		t.Errorf("own uid refused: %v", err)
	}
	a, b := net.Pipe()
	defer func() { _, _ = a.Close(), b.Close() }()
	if err := CheckPeerUID(a); !errors.Is(err, ErrPeerUnknown) {
		t.Errorf("pipe: %v, want ErrPeerUnknown", err)
	}
}
