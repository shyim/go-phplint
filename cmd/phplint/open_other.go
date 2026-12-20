//go:build !unix

package main

import (
	"errors"
	"io"
	"os"
)

func readRegularFile(path string, bufPtr *[]byte) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, errors.New("directories are not supported")
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	source, readErr := readAllWithBuf(file, info.Size(), bufPtr)
	closeErr := file.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return source, nil
}

func readAllWithBuf(file *os.File, size int64, bufPtr *[]byte) ([]byte, error) {
	want := 512
	if size > 0 {
		if size+1 > int64(int(^uint(0)>>1)) {
			return nil, errors.New("file too large")
		}
		want = int(size) + 1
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
		n, err := file.Read(buf[len(buf):cap(buf)])
		buf = buf[:len(buf)+n]
		if err != nil {
			*bufPtr = buf
			if errors.Is(err, io.EOF) {
				return buf, nil
			}
			return nil, err
		}
	}
}
