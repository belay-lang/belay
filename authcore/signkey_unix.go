//go:build unix

package authcore

import "syscall"

// dupKeyFD returns a private duplicate of a borrowed descriptor. os.NewFile
// arms a finalizer that closes the wrapped descriptor number when the wrapper
// is collected; a borrowed descriptor must therefore be duplicated and only
// the duplicate wrapped, so the finalizer can never close the caller's fd.
func dupKeyFD(fd int) (int, error) {
	return syscall.Dup(fd)
}

// closeKeyFD closes a descriptor returned by dupKeyFD that was not handed to
// an os.File.
func closeKeyFD(fd int) error {
	return syscall.Close(fd)
}
