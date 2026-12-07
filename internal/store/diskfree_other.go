//go:build !(linux || darwin || freebsd)

package store

// diskFree cannot tell on this platform, so the free-space check is skipped.
func diskFree(string) (uint64, bool, error) { return 0, false, nil }
