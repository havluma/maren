//go:build windows

package proc

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// fixUserPath edits Path in HKEY_CURRENT_USER\Environment and tells running
// programs (Explorer, Windows Terminal) that it changed.
func fixUserPath(out, in string) (string, func() error, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return "", nil, err
	}
	defer k.Close()
	old, typ, err := k.GetStringValue("Path")
	had := err == nil
	if err != nil && err != registry.ErrNotExist {
		return "", nil, err
	}
	expand := func(s string) string {
		if e, err := registry.ExpandString(s); err == nil {
			return e
		}
		return s
	}
	now, said := EditPathList(old, ";", out, in, expand)
	if now == old {
		return "", func() error { return nil }, nil
	}
	set := func(v string) error {
		k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		if typ == registry.SZ {
			err = k.SetStringValue("Path", v)
		} else {
			err = k.SetExpandStringValue("Path", v)
		}
		broadcastEnvironment()
		return err
	}
	if err := set(now); err != nil {
		return "", nil, err
	}
	return said, func() error {
		if had {
			return set(old)
		}
		k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		err = k.DeleteValue("Path")
		broadcastEnvironment()
		return err
	}, nil
}

func broadcastEnvironment() {
	const hwndBroadcast, wmSettingChange, smtoAbortIfHung = 0xffff, 0x001A, 0x0002
	env, _ := syscall.UTF16PtrFromString("Environment")
	var res uintptr
	_, _, _ = syscall.NewLazyDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(
		hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 5000, uintptr(unsafe.Pointer(&res)))
}
