package store

import (
	"context"
	"errors"
	"time"

	"main/model"
)

var ErrNotFound = errors.New("not found")
var ErrDuplicate = errors.New("already exists")

type User struct {
	CAN          string
	Username     string
	PasswordHash string
}

// Store is the persistence boundary. Every people operation takes the owner's CAN, so no query can reach another customer's rows.
type Store interface {
	CreateUser(ctx context.Context, can, username, passwordHash string) error
	GetUserByUsername(ctx context.Context, username string) (User, error)
	ListPeople(ctx context.Context, can string) ([]model.People, error)
	AddPerson(ctx context.Context, can, name string, dateOfBirth time.Time) (int64, error)
}
