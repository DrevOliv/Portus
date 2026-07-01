//go:build !linux

package wifi

import "errors"

// NewBackend is a stub on non-Linux platforms: NetworkManager/D-Bus only exist
// on Linux. On your Mac you run the dev server with a FakeBackend instead, so
// this is never called there — it exists only so the code compiles.
func NewBackend() (Backend, error) {
	return nil, errors.New("NetworkManager backend is only available on Linux; use the dev server with a fake")
}
