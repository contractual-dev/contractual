// SPDX-License-Identifier: Apache-2.0

//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package npmconsumer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// Use the same location across isolated HOME and TMPDIR settings on a host.
// The empty directory is only an inode for flock. A dead writer leaves no
// persistent reservation and a later writer can reuse and remove the inode.
func tryVersionLock(key string) (func(), error) {
	path := filepath.Join("/tmp", fmt.Sprintf("contractual-%d-%s", os.Getuid(), key))
	if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || st.Uid != uint32(os.Getuid()) || st.Mode&0077 != 0 {
		unix.Close(fd)
		return nil, errors.New("unsafe local publication lock")
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		unix.Close(fd)
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, nil
		}
		return nil, err
	}
	// A previous holder may have unlinked this directory while we were
	// opening it. Never claim a lock that a new writer cannot observe.
	var now unix.Stat_t
	if err := unix.Lstat(path, &now); err != nil || st.Dev != now.Dev || st.Ino != now.Ino {
		unix.Close(fd)
		return nil, nil
	}
	return func() {
		unix.Rmdir(path)
		unix.Close(fd)
	}, nil
}
