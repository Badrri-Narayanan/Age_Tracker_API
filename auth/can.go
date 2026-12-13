package auth

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
)

const canDigits = 10

var canPattern = regexp.MustCompile(`^[1-9][0-9]{9}$`)

// NewCAN returns a random 10-digit Customer Account Number. It is random rather than sequential so one CAN gives no hint of another.
func NewCAN() (string, error) {
	low := new(big.Int).Exp(big.NewInt(10), big.NewInt(canDigits-1), nil)
	span := new(big.Int).Mul(low, big.NewInt(9))
	n, err := rand.Int(rand.Reader, span)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d", n.Add(n, low)), nil
}

func IsValidCAN(can string) bool {
	return canPattern.MatchString(can)
}
