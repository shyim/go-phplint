//go:build unix

package main

import (
	"errors"
	"os"
	"syscall"
)

func readRegularFile(path string, bufPtr *[]byte) ([]byte, error) {
	// Open with O_NONBLOCK so FIFOs do not block before fstat rejects them.
	var fd int
	var err error
	for {
		fd, err = syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}

	var st syscall.Stat_t
	for {
		err = syscall.Fstat(fd, &st)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		_ = syscall.Close(fd)
		return nil, &os.PathError{Op: "stat", Path: path, Err: err}
	}

	fileType := uint32(st.Mode) & syscall.S_IFMT
	if fileType == syscall.S_IFDIR {
		_ = syscall.Close(fd)
		return nil, errors.New("directories are not supported")
	}
	if fileType != syscall.S_IFREG {
		_ = syscall.Close(fd)
		return nil, errors.New("not a regular file")
	}

	want := 512
	if st.Size > 0 {
		if st.Size+1 > int64(int(^uint(0)>>1)) {
			_ = syscall.Close(fd)
			return nil, errors.New("file too large")
		}
		want = int(st.Size) + 1
	}

	buf := *bufPtr
	if cap(buf) < want {
		buf = make([]byte, 0, want)
	} else {
		buf = buf[:0]
	}

	for {
		if len(buf) == cap(buf) {
			grow := cap(buf) * 2
			if grow < 512 {
				grow = 512
			}
			next := make([]byte, len(buf), grow)
			copy(next, buf)
			buf = next
		}
		n, readErr := syscall.Read(fd, buf[len(buf):cap(buf)])
		if readErr == syscall.EINTR {
			continue
		}
		if n > 0 {
			buf = buf[:len(buf)+n]
		}
		if readErr != nil {
			*bufPtr = buf
			_ = syscall.Close(fd)
			return nil, &os.PathError{Op: "read", Path: path, Err: readErr}
		}
		if n == 0 {
			*bufPtr = buf
			if closeErr := syscall.Close(fd); closeErr != nil {
				return nil, &os.PathError{Op: "close", Path: path, Err: closeErr}
			}
			return buf, nil
		}
	}
}
