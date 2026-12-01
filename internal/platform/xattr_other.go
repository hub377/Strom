//go:build !linux && !darwin

package platform

import "syscall"

func osXattrName(name string) string { return name }

func listXattrRaw(string) ([]string, error)      { return nil, syscall.ENOTSUP }
func getXattrRaw(string, string) ([]byte, error) { return nil, syscall.ENOTSUP }
func setXattrRaw(string, string, []byte) error   { return syscall.ENOTSUP }
