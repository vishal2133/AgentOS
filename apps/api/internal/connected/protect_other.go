//go:build !windows

package connected

func protect([]byte, bool) ([]byte, error) { return nil, ErrConnect }
