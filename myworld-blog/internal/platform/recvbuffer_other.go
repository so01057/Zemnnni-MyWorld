//go:build !linux

package platform

// setRecvBuffer does nothing: the service is deployed on Linux only, elsewhere it just has to start.
func setRecvBuffer(uintptr, int) error { return nil }
