// SPDX-License-Identifier: Apache-2.0

package npmconsumer

import (
	"errors"

	"golang.org/x/sys/windows"
)

// Reserve the object name rather than a thread-owned mutex. The kernel
// releases the last reference even when the process is interrupted.
func tryVersionLock(key string) (func(), error) {
	name, err := windows.UTF16PtrFromString("Local\\Contractual-" + key)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(handle)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return func() { windows.CloseHandle(handle) }, nil
}
