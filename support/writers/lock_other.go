//go:build !linux && !darwin

package writers

func lock(string, int) (func(), error) { return nil, ErrUnavailable }
