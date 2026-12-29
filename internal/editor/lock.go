package editor

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// File locking, as Eagle 9.6.1's (its help, "File Locking", and
// tools/refharness/uisteps/settings.py's lock case): a file loaded in an
// editor is locked with ".<name>.lck" beside it, three lines (CRLF) of the
// user, the host and the time ("31.01.2000 16:05.09"), while SET LOCKING
// is on (Options > Backup / Locking: Enable file locking; off by
// default). Locks of others are respected whether locking is on or not:
// loading such a file asks what to do, and WRITE to it warns.

// LockInfo is who holds a lock.
type LockInfo struct{ User, Host, At string }

// Text is Eagle's description of a lock on a file.
func (l LockInfo) Text(path string) string {
	return fmt.Sprintf("'%s' is locked on host '%s' from owner '%s' at %s.", filepath.ToSlash(path), l.Host, l.User, l.At)
}

var ownLocks = struct {
	sync.Mutex
	m map[string]bool
}{m: map[string]bool{}}

// LockPath is the lock file of a file.
func LockPath(path string) string {
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".lck")
}

func lockKey(path string) string {
	p, _ := filepath.Abs(path)
	return strings.ToLower(p)
}

// ForeignLock reports a lock on a file that this program did not make.
func ForeignLock(path string) (LockInfo, bool) {
	if path == "" {
		return LockInfo{}, false
	}
	ownLocks.Lock()
	own := ownLocks.m[lockKey(path)]
	ownLocks.Unlock()
	if own {
		return LockInfo{}, false
	}
	b, err := os.ReadFile(LockPath(path))
	if err != nil {
		return LockInfo{}, false
	}
	l := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	for len(l) < 3 {
		l = append(l, "")
	}
	return LockInfo{User: l[0], Host: l[1], At: l[2]}, true
}

// Lock locks a file for this program when locking is on, the file exists
// and no one else holds a lock on it.
func Lock(path string) {
	if path == "" || SharedSettings.Option("LOCKING") != "ON" {
		return
	}
	if _, err := os.Stat(path); err != nil {
		return
	}
	if _, ok := ForeignLock(path); ok {
		return
	}
	k := lockKey(path)
	ownLocks.Lock()
	defer ownLocks.Unlock()
	if ownLocks.m[k] {
		return
	}
	name := os.Getenv("USERNAME")
	if u, err := user.Current(); err == nil && name == "" {
		name = filepath.Base(u.Username)
	}
	host, _ := os.Hostname()
	text := name + "\r\n" + host + "\r\n" + time.Now().Format("02.01.2006 15:04.05") + "\r\n"
	if os.WriteFile(LockPath(path), []byte(text), 0o644) == nil {
		ownLocks.m[k] = true
	}
}

// Unlock removes this program's lock of a file.
func Unlock(path string) {
	if path == "" {
		return
	}
	k := lockKey(path)
	ownLocks.Lock()
	defer ownLocks.Unlock()
	if ownLocks.m[k] {
		os.Remove(LockPath(path))
		delete(ownLocks.m, k)
	}
}

// Locked reports whether this program holds a lock of a file.
func Locked(path string) bool {
	ownLocks.Lock()
	defer ownLocks.Unlock()
	return ownLocks.m[lockKey(path)]
}

// UnlockAll removes all of this program's locks (on exit).
func UnlockAll() {
	ownLocks.Lock()
	defer ownLocks.Unlock()
	for k := range ownLocks.m {
		os.Remove(LockPath(k))
	}
	ownLocks.m = map[string]bool{}
}

// DeleteLock removes a lock file, whoever made it (the File locking
// question's Delete lock).
func DeleteLock(path string) error {
	Unlock(path)
	return os.Remove(LockPath(path))
}
