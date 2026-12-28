// SPDX-License-Identifier: Apache-2.0

package npmconsumer

import (
	"strings"
	"testing"
)

func TestUploadFailureUsesNpmCodeInsteadOfMatchingArbitraryDigits(t *testing.T) {
	for _, tc := range []struct{ diagnostic, want string }{
		{"npm error code FETCH_ERROR\nnpm error request to http://localhost:40937/ failed", "timed out"},
		{"npm error code ETIMEDOUT\nnpm error /tmp/e403-conflict-409", "timed out"},
		{"npm error code E409\r\n", "version conflict"},
		{"npm ERR! code EPUBLISHCONFLICT", "version conflict"},
		{"npm error code E403", "permission denied"},
		{"npm ERR! code E401", "permission denied"},
		{"npm error 409 conflict at /tmp/e403", "or failed"},
	} {
		err := uploadFailure([]byte(tc.diagnostic+"\nnpm error private-value"), "@example/orders", "1.0.0")
		if !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private-value") {
			t.Errorf("got %q, want safe diagnostic containing %q", err, tc.want)
		}
	}
}
