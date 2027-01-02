package sqlite

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"api-supply-hub/backend/internal/model"
)

// Store 是 DAO 接口的 SQLite 实现（GORM）。
type Store struct {
	DB *gorm.DB
}

// Open 打开 SQLite 数据库并自动建表。DSN 为文件路径，":memory:" 可用于测试。
func Open(dsn string) (*Store, error) {
	if dsn != ":memory:" && !strings.HasPrefix(dsn, "file:") {
		dir := filepath.Dir(dsn)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create db dir: %w", err)
			}
		}
	}
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.New(log.New(os.Stderr, "\r\n", log.LstdFlags), logger.Config{SlowThreshold: 200 * time.Millisecond, LogLevel: logger.Warn, IgnoreRecordNotFoundError: true})})
	if err != nil {
		return nil, err
	}
	s := &Store{DB: db}
	if err := s.Migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Migrate() error {
	return s.DB.AutoMigrate(
		&model.User{}, &model.Session{}, &model.MainSite{}, &model.Channel{},
		&model.ChannelTest{}, &model.PushJob{}, &model.UsageChannelState{},
		&model.UsageSnapshot{}, &model.UsageDelta{}, &model.UsageDaily{},
		&model.UsageIssue{}, &model.SyncJob{}, &model.Setting{}, &model.AuditLog{},
	)
}

// Close 关闭数据库连接（主要供测试使用）。
func (s *Store) Close() error {
	sqlDB, err := s.DB.DB()
	if err == nil {
		return sqlDB.Close()
	}
	return err
}
