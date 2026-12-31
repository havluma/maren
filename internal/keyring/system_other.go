//go:build !windows

package keyring

import "runtime"

func systemStore() store { return unixStore(runtime.GOOS) }
