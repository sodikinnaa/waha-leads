//go:build linux || darwin

package app

import "syscall"

// diskFree: sisa ruang (byte) di disk tempat path berada; false = tidak diketahui.
func diskFree(path string) (uint64, bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, false
	}
	return uint64(st.Bavail) * uint64(st.Bsize), true
}
