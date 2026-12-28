//go:build windows

package authcore

import "syscall"

// dupKeyFD returns a private duplicate handle of a borrowed descriptor.
// os.NewFile arms a finalizer that closes the wrapped handle when the wrapper
// is collected; a borrowed handle must therefore be duplicated and only the
// duplicate wrapped, so the finalizer can never close the caller's handle.
// Windows' DuplicateHandle is the counterpart of syscall.Dup.
func dupKeyFD(fd int) (int, error) {
	cur, err := syscall.GetCurrentProcess()
	if err != nil {
		return -1, err
	}
	var dup syscall.Handle
	if err := syscall.DuplicateHandle(
		cur,
		syscall.Handle(uintptr(fd)),
		cur,
		&dup,
		0,     // desired access: 0 with DUPLICATE_SAME_ACCESS
		false, // not inheritable
		syscall.DUPLICATE_SAME_ACCESS,
	); err != nil {
		return -1, err
	}
	return int(dup), nil
}

// closeKeyFD closes a handle returned by dupKeyFD that was not handed to an
// os.File.
func closeKeyFD(fd int) error {
	return syscall.CloseHandle(syscall.Handle(uintptr(fd)))
}
