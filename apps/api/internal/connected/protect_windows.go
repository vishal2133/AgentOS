package connected

import (
	"runtime"
	"syscall"
	"unsafe"
)

type blob struct {
	size uint32
	data *byte
}

func protect(data []byte, encrypt bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, ErrConnect
	}
	name := "CryptUnprotectData"
	if encrypt {
		name = "CryptProtectData"
	}
	dll := syscall.NewLazyDLL(`C:\Windows\System32\crypt32.dll`)
	in := blob{uint32(len(data)), &data[0]}
	var out blob
	ok, _, _ := dll.NewProc(name).Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(data)
	if ok == 0 || out.data == nil {
		return nil, ErrConnect
	}
	defer syscall.LocalFree(syscall.Handle(uintptr(unsafe.Pointer(out.data))))
	return append([]byte(nil), unsafe.Slice(out.data, out.size)...), nil
}
