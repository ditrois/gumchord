//go:build linux || darwin

package writers

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func lock(path string, inherited int) (func(), error) {
	var fd int
	var err error
	if inherited >= 0 {
		fd, err = unix.Dup(inherited)
		if err == nil {
			unix.CloseOnExec(fd)
		}
	} else {
		fd, err = unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	}
	if err != nil {
		return nil, ErrUnavailable
	}
	if !sameLock(path, fd) {
		unix.Close(fd)
		return nil, ErrUnavailable
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		unix.Close(fd)
		if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
			return nil, ErrBusy
		}
		return nil, ErrUnavailable
	}
	if !sameLock(path, fd) {
		unix.Flock(fd, unix.LOCK_UN)
		unix.Close(fd)
		return nil, ErrUnavailable
	}
	return func() { unix.Flock(fd, unix.LOCK_UN); unix.Close(fd) }, nil
}

func sameLock(path string, fd int) bool {
	var current, opened unix.Stat_t
	if unix.Lstat(path, &current) != nil || unix.Fstat(fd, &opened) != nil {
		return false
	}
	for _, info := range []unix.Stat_t{current, opened} {
		if info.Mode&unix.S_IFMT != unix.S_IFREG || info.Nlink != 1 || info.Uid != uint32(os.Geteuid()) || info.Mode&0o022 != 0 {
			return false
		}
	}
	return current.Dev == opened.Dev && current.Ino == opened.Ino
}
