package main

import (
	"os"
	"syscall"
)

// A second hard link could refer to a document outside JarvisWorkspace.
func singleLink(f *os.File) bool {
	var info syscall.ByHandleFileInformation
	return syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &info) == nil && info.NumberOfLinks == 1
}
