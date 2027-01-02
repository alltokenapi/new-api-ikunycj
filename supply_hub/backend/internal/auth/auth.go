package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"api-supply-hub/backend/internal/crypto"
	"api-supply-hub/backend/internal/model"
)

const SessionTTL = 7 * 24 * time.Hour

var (
	ErrInvalidCredentials = errors.New("用户名或密码错误")
	ErrAccountDisabled    = errors.New("账号已停用")
	ErrForbidden          = errors.New("无权限执行此操作")
)

type Service struct {
	Users    model.UserRepo
	Sessions model.SessionRepo
	Audits   model.AuditRepo
	Cipher   *crypto.Cipher
}

func HashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	return string(b), err
}

func CheckPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// RandomPassword 生成 16 位随机密码（字母数字）。
func RandomPassword() string {
	const chars = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "ChangeMe12345678"
	}
	for i := range buf {
		buf[i] = chars[int(buf[i])%len(chars)]
	}
	return string(buf)
}

func newToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Login 校验账号密码，成功后创建会话并返回明文 token。
func (s *Service) Login(ctx context.Context, username, password, ip, ua string) (*model.User, string, error) {
	u, err := s.Users.GetByUsername(ctx, strings.TrimSpace(username))
	if err != nil || u == nil {
		return nil, "", ErrInvalidCredentials
	}
	if u.Status != model.StatusEnabled {
		return nil, "", ErrAccountDisabled
	}
	if !CheckPassword(u.PasswordHash, password) {
		return nil, "", ErrInvalidCredentials
	}
	token, err := newToken()
	if err != nil {
		return nil, "", err
	}
	now := time.Now().Unix()
	sess := &model.Session{
		UserId: u.Id, TokenHash: hashToken(token), Ip: ip, UserAgent: truncate(ua, 255),
		ExpiresAt: now + int64(SessionTTL.Seconds()), CreatedAt: now,
	}
	if err := s.Sessions.Create(ctx, sess); err != nil {
		return nil, "", err
	}
	return u, token, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	sess, err := s.Sessions.GetByTokenHash(ctx, hashToken(token))
	if err != nil || sess == nil {
		return nil
	}
	return s.Sessions.Delete(ctx, sess.Id)
}

func (s *Service) UserByToken(ctx context.Context, token string) (*model.User, error) {
	if token == "" {
		return nil, nil
	}
	sess, err := s.Sessions.GetByTokenHash(ctx, hashToken(token))
	if err != nil || sess == nil {
		return nil, nil
	}
	if sess.ExpiresAt < time.Now().Unix() {
		_ = s.Sessions.Delete(ctx, sess.Id)
		return nil, nil
	}
	return s.Users.GetByID(ctx, sess.UserId)
}

func (s *Service) ChangePassword(ctx context.Context, u *model.User, oldPw, newPw string) error {
	if !CheckPassword(u.PasswordHash, oldPw) {
		return ErrInvalidCredentials
	}
	if len(newPw) < 8 {
		return errors.New("新密码至少 8 位")
	}
	hash, err := HashPassword(newPw)
	if err != nil {
		return err
	}
	if err := s.Users.SetPassword(ctx, u.Id, hash, time.Now().Unix()); err != nil {
		return err
	}
	_ = s.Sessions.DeleteByUserId(ctx, u.Id)
	return nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
