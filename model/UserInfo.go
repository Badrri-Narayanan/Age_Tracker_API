package model

type UserInfo struct {
	Name        string `json:"name"`
	DateOfBirth string `json:"date_of_birth"`
}

type Credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}
