//go:build windows

package keyring

import (
	"context"
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

func systemStore() store { return credman{} }

// credman is Windows Credential Manager (generic credentials named
// maren:<name>, kept for this user on this machine).
type credman struct{}

var (
	advapi32       = windows.NewLazySystemDLL("advapi32.dll")
	procCredWrite  = advapi32.NewProc("CredWriteW")
	procCredRead   = advapi32.NewProc("CredReadW")
	procCredDelete = advapi32.NewProc("CredDeleteW")
	procCredFree   = advapi32.NewProc("CredFree")
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
	credMaxBlob             = 5 * 512
)

// credential is CREDENTIALW.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

func (credman) name() string { return "Windows Credential Manager" }

func target(n string) (*uint16, error) { return windows.UTF16PtrFromString(service + ":" + n) }

func (credman) get(_ context.Context, n string) (string, bool, error) {
	t, err := target(n)
	if err != nil {
		return "", false, err
	}
	var c *credential
	r, _, err := procCredRead.Call(uintptr(unsafe.Pointer(t)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&c)))
	if r == 0 {
		if errors.Is(err, windows.ERROR_NOT_FOUND) {
			return "", false, nil
		}
		return "", false, err
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(c))) //nolint:errcheck
	if c.CredentialBlobSize == 0 || c.CredentialBlob == nil {
		return "", true, nil
	}
	return string(unsafe.Slice(c.CredentialBlob, c.CredentialBlobSize)), true, nil
}

func (credman) set(_ context.Context, n, v string) error {
	if len(v) > credMaxBlob {
		return errors.New("too long for Credential Manager")
	}
	t, err := target(n)
	if err != nil {
		return err
	}
	user, _ := windows.UTF16PtrFromString(service)
	blob := []byte(v)
	c := credential{Type: credTypeGeneric, TargetName: t, UserName: user, Persist: credPersistLocalMachine,
		CredentialBlobSize: uint32(len(blob)), CredentialBlob: &blob[0]}
	if r, _, err := procCredWrite.Call(uintptr(unsafe.Pointer(&c)), 0); r == 0 {
		return err
	}
	return nil
}

func (credman) del(_ context.Context, n string) error {
	t, err := target(n)
	if err != nil {
		return err
	}
	if r, _, err := procCredDelete.Call(uintptr(unsafe.Pointer(t)), credTypeGeneric, 0); r == 0 && !errors.Is(err, windows.ERROR_NOT_FOUND) {
		return err
	}
	return nil
}
