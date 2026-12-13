package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"main/model"

	"github.com/lib/pq"
)

const uniqueViolation = "23505"

type Postgres struct {
	db *sql.DB
}

func NewPostgres(db *sql.DB) *Postgres {
	return &Postgres{db: db}
}

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == uniqueViolation
}

func (p *Postgres) CreateUser(ctx context.Context, can, username, passwordHash string) error {
	_, err := p.db.ExecContext(ctx, "SELECT register_user($1, $2, $3);", can, username, passwordHash)
	if isUniqueViolation(err) {
		return ErrDuplicate
	}
	return err
}

func (p *Postgres) GetUserByUsername(ctx context.Context, username string) (User, error) {
	var u User
	err := p.db.QueryRowContext(ctx, "SELECT can, username, password_hash FROM get_user_by_username($1);", username).
		Scan(&u.CAN, &u.Username, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func (p *Postgres) ListPeople(ctx context.Context, can string) ([]model.People, error) {
	rows, err := p.db.QueryContext(ctx, "SELECT id, name, date_of_birth FROM get_list_of_people($1, '');", can)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	people := []model.People{}
	for rows.Next() {
		var person model.People
		if err := rows.Scan(&person.Id, &person.Name, &person.DateOfBirth); err != nil {
			return nil, err
		}
		people = append(people, person)
	}
	return people, rows.Err()
}

func (p *Postgres) AddPerson(ctx context.Context, can, name string, dateOfBirth time.Time) (int64, error) {
	var id int64
	err := p.db.QueryRowContext(ctx, "SELECT add_people($1, $2, $3);", can, name, dateOfBirth).Scan(&id)
	if isUniqueViolation(err) {
		return 0, ErrDuplicate
	}
	return id, err
}
