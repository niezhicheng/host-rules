package system

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"hostrules/server/global"
	systemReq "hostrules/server/model/system/request"
	systemRes "hostrules/server/model/system/response"
)

const (
	sessionTTL  = 12 * time.Hour
	maxSessions = 128
)

var ErrCredentials = errors.New("账号或密码有误")

// Sessions live in memory; restarting the control plane signs everyone out.
var sessions = struct {
	sync.Mutex
	expiry map[string]time.Time
}{expiry: make(map[string]time.Time)}

type UserService struct{}

func EqualSecret(first, second string) bool {
	a, b := sha256.Sum256([]byte(first)), sha256.Sum256([]byte(second))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

func (s *UserService) Login(l systemReq.Login) (res systemRes.LoginResponse, err error) {
	admin := global.GVA_CONFIG.Admin
	if !EqualSecret(admin.Password, l.Password) || l.Username != admin.Username {
		return res, ErrCredentials
	}
	key := make([]byte, 32)
	if _, err = rand.Read(key); err != nil {
		return res, err
	}
	token := hex.EncodeToString(key)
	now := time.Now()
	sessions.Lock()
	defer sessions.Unlock()
	for key, expiry := range sessions.expiry {
		if !expiry.After(now) {
			delete(sessions.expiry, key)
		}
	}
	if len(sessions.expiry) >= maxSessions {
		return res, errors.New("管理会话已达到上限")
	}
	sessions.expiry[token] = now.Add(sessionTTL)
	return systemRes.LoginResponse{User: s.GetUserInfo(), Token: token, ExpiresAt: now.Add(sessionTTL)}, nil
}

func (s *UserService) Logout(token string) {
	sessions.Lock()
	delete(sessions.expiry, token)
	sessions.Unlock()
}

func (s *UserService) ValidSession(token string) bool {
	sessions.Lock()
	expiry := sessions.expiry[token]
	sessions.Unlock()
	return expiry.After(time.Now())
}

func (s *UserService) GetUserInfo() systemRes.UserInfo {
	return systemRes.UserInfo{UserID: 1, Username: global.GVA_CONFIG.Admin.Username, Roles: []string{"R_SUPER"}}
}
