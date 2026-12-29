//go:build js && wasm

package authcore

import "errors"

// dupKeyFD exists so the package compiles for the site's browser check bridge
// (GOOS=js GOARCH=wasm, sitegen/main.go buildWasm). The wasm port exposes no
// descriptor-duplication syscall, and a browser has no supervisor fd to borrow
// — the fd key transport is unreachable there. Fail closed with the shape the
// caller already reports: readFD turns the error into a belayerr.Key refusal.
func dupKeyFD(fd int) (int, error) {
	return -1, errors.New("key fd transport is unavailable in the browser tier")
}

// closeKeyFD closes a descriptor returned by dupKeyFD that was not handed to
// an os.File. dupKeyFD above never returns an open descriptor, so there is
// nothing to close; the signature exists so the caller compiles unchanged.
func closeKeyFD(fd int) error {
	return nil
}
