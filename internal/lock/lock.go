// Package lock guards single-instance daemon startup with OS-level file locks
// and a health endpoint.
package lock

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ErrAlreadyRunning indicates that an active WrongTrace daemon instance already exists.
var ErrAlreadyRunning = errors.New("wrongtrace daemon is already running")

// healthServiceMarker is the "service" value GET /api/health reports. It is
// what distinguishes our daemon from any other process that happens to answer
// 200 on the same port; keep it in sync with the server's Health handler.
const healthServiceMarker = "wrongtrace"

// InstanceLock represents an exclusively held single-instance lock.
type InstanceLock struct {
	dir      string
	lockPath string
	pidPath  string
	file     *os.File
	// pid is the content this instance wrote to pidPath, or "" when that
	// advisory write failed. Release only removes a pid file that still
	// carries it.
	pid string
}

// Acquire attempts to acquire the single-instance daemon lock in dataDir.
// If an active daemon is detected (via health check or OS process check),
// it returns ErrAlreadyRunning.
func Acquire(dataDir string, port int) (*InstanceLock, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create lock dir: %w", err)
	}

	pidPath := filepath.Join(dataDir, "daemon.pid")
	lockPath := filepath.Join(dataDir, "daemon.lock")

	// 1. Check if an existing PID is registered and alive
	livePID := 0
	if raw, err := os.ReadFile(pidPath); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && pid > 0 {
			if isDaemonAlive(pid, port) {
				if port > 0 {
					return nil, fmt.Errorf("%w (PID %d on port %d)", ErrAlreadyRunning, pid, port)
				}
				// Without a port, "alive" only means some process has this
				// PID, which a recycled PID satisfies. Let the lock decide and
				// keep the PID for the message if it really is held.
				livePID = pid
			}
		}
	}

	// 2. Also check if the port is already actively responding as WrongTrace
	if isPortActive(port) {
		return nil, fmt.Errorf("%w (active endpoint detected at http://localhost:%d)", ErrAlreadyRunning, port)
	}

	// 3. Acquire the OS-level single-instance lock. The PID/port pre-checks
	// above only produce friendly error messages; this non-blocking lock is
	// the authoritative gate — it closes the check-then-act window where two
	// concurrently started daemons both passed step 1 and 2, and the
	// different-port bypass where a healthy daemon on another port was
	// invisible to isDaemonAlive.
	f, err := TryFile(lockPath)
	if err != nil {
		if errors.Is(err, ErrAlreadyRunning) {
			if livePID > 0 {
				return nil, fmt.Errorf("%w (PID %d, lock file held by another daemon)", ErrAlreadyRunning, livePID)
			}
			return nil, fmt.Errorf("%w (lock file held by another daemon)", ErrAlreadyRunning)
		}
		return nil, err
	}

	// Record current PID. The file is advisory -- it only feeds the friendly
	// message in step 1 -- so a failed write must not give up the lock: the
	// caller treats any non-ErrAlreadyRunning error as "continue unlocked",
	// which let every start run concurrently while daemon.pid was unwritable.
	currentPID := strconv.Itoa(os.Getpid())
	if err := os.WriteFile(pidPath, []byte(currentPID), 0o644); err != nil {
		currentPID = ""
	}

	return &InstanceLock{
		dir:      dataDir,
		lockPath: lockPath,
		pidPath:  pidPath,
		file:     f,
		pid:      currentPID,
	}, nil
}

// TryFile takes a non-blocking exclusive lock until the returned file is closed.
// Keep the lock file in place so all callers lock the same filesystem object.
func TryFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	if err := tryLock(f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return f, nil
}

// Release releases the lock and removes the PID file. daemon.lock itself is
// deliberately kept: removing it would let a second process open a new file
// (new inode) and lock that instead of contending with the live lock holder.
//
// The PID file is removed BEFORE the handle closes, and only if it still
// carries our PID: once the lock is released a successor can acquire it and
// write its own PID, which a later remove would delete. Release is idempotent.
func (l *InstanceLock) Release() {
	if l == nil || l.file == nil {
		return
	}
	if l.pid != "" {
		if raw, err := os.ReadFile(l.pidPath); err == nil && strings.TrimSpace(string(raw)) == l.pid {
			_ = os.Remove(l.pidPath)
		}
	}
	_ = l.file.Close() // closing the handle releases the OS lock
	l.file = nil
}

// isDaemonAlive checks if a process with the given PID is running and responds on the health port.
func isDaemonAlive(pid int, port int) bool {
	if pid == os.Getpid() {
		return false
	}
	if isPortActive(port) {
		return true
	}
	if port > 0 {
		// If port is configured but not answering health checks, the daemon is not running.
		// Never block startup due to unrelated OS processes with recycled PIDs.
		return false
	}
	return isProcessAlive(pid)
}

// isPortActive reports whether a WrongTrace daemon -- specifically, not merely
// something -- is already answering on the port.
//
// A bare 200 is not enough evidence. {"ok":true,"status":"ok"} is the most
// generic health shape there is, and an SPA dev server answering every path
// with index.html returns 200 too. Trusting the status code alone made an
// unrelated process holding the port abort startup with the wrong diagnosis
// ("wrongtrace daemon is already running"), which sends the operator hunting
// for a daemon that does not exist instead of for the port conflict that does.
// So the body must carry our own service marker.
//
// A false negative here is safe: it only loses the friendly message. The
// authoritative single-instance gate is the OS lock on daemon.lock, which a
// real second daemon cannot pass regardless of what this probe concludes.
func isPortActive(port int) bool {
	if port <= 0 {
		return false
	}
	client := http.Client{Timeout: 300 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://localhost:%d/api/health", port))
	if err != nil || resp == nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	// Bounded read: a foreign server on this port may stream indefinitely.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	if err != nil {
		return false
	}
	var payload struct {
		Service string `json:"service"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return false
	}
	return payload.Service == healthServiceMarker
}
