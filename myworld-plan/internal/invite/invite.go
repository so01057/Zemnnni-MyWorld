// Package invite makes the codes people read and type: joining a calendar, linking a period
// share. Eight characters from 32 upper-case letters and digits without the look-alike 0/O and
// 1/I.
//
// Java counterpart: com.zemnnni.plan.global.util.InviteCodes.
package invite

import (
	"crypto/rand"
	"math/big"
)

// Length is the code length.
const Length = 8

// Chars are the characters a code uses.
const Chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

var charCount = big.NewInt(int64(len(Chars)))

// Unique makes codes until inUse says one is free. Each domain decides what "in use" means
// (an active share, any calendar), so the caller passes the check. 32^8 codes make a clash rare.
func Unique(inUse func(code string) (bool, error)) (string, error) {
	for {
		code := Random()
		used, err := inUse(code)
		if err != nil {
			return "", err
		}
		if !used {
			return code, nil
		}
	}
}

// Random makes one code.
func Random() string {
	b := make([]byte, Length)
	for i := range b {
		n, err := rand.Int(rand.Reader, charCount)
		if err != nil {
			panic(err)
		}
		b[i] = Chars[n.Int64()]
	}
	return string(b)
}
