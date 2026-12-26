package response

import "time"

type UserInfo struct {
	UserID   uint     `json:"userId"`
	Username string   `json:"userName"`
	Roles    []string `json:"roles"`
	Email    string   `json:"email"`
}

type LoginResponse struct {
	User      UserInfo  `json:"user"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}
