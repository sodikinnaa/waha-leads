//go:build !linux && !darwin

package app

func diskFree(string) (uint64, bool) { return 0, false }
