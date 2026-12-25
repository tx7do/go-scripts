package host

import (
	"testing"

	"github.com/stretchr/testify/assert"
	lua "github.com/yuin/gopher-lua"
)

// Regression test: passing an array-like Lua table to encrypt_payload /
// decrypt_payload / has_encrypted_payload must raise a Lua error instead of
// panicking the Go host with a failed type assertion.
func TestCryptoPayload_RejectsArrayTableWithoutPanic(t *testing.T) {
	L := lua.NewState()
	defer L.Close()

	RegisterCrypto(L, nil)

	for _, fn := range []string{"encrypt_payload", "decrypt_payload", "has_encrypted_payload"} {
		err := L.DoString(`local c = require("kratos_crypto"); c.` + fn + `({"a", "b"})`)
		assert.Error(t, err, "expected Lua error for %s on array table", fn)
		assert.Contains(t, err.Error(), "expected a key-value table")
	}
}
