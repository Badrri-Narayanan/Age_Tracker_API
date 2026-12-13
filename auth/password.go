package auth

import (
	"errors"

	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12

// bcrypt only looks at the first 72 bytes, so longer passwords are rejected rather than silently truncated.
const MaxPasswordBytes = 72
const MinPasswordLength = 8

var ErrPasswordLength = errors.New("password must be between 8 and 72 bytes")

// dummyHash lets a login for an unknown user spend as long as a real one, so response time does not reveal which usernames exist.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("timing-equaliser-not-a-real-password"), bcryptCost)

func HashPassword(password string) (string, error) {
	if len(password) < MinPasswordLength || len(password) > MaxPasswordBytes {
		return "", ErrPasswordLength
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func SpendTimeOnMissingUser(password string) {
	_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
}
