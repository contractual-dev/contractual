// SPDX-License-Identifier: Apache-2.0

//go:build !windows && !darwin && !linux && !freebsd && !netbsd && !openbsd && !dragonfly

package npmconsumer

import "errors"

func tryVersionLock(string) (func(), error) {
	return nil, errors.New("local publication locks unavailable on this platform")
}
