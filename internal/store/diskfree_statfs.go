//go:build linux || darwin || freebsd

package store

import "golang.org/x/sys/unix"

// diskFree is the space statfs(2) reports available to an unprivileged
// process (f_bavail, not f_bfree: the blocks reserved for root are not ours).
func diskFree(dir string) (uint64, bool, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, false, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), true, nil //nolint:unconvert,gosec // field types differ by platform
}
