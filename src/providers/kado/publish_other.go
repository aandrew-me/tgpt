//go:build !windows

package kado

import "os"

func publishID(from, to string) error {
	return os.Link(from, to)
}
