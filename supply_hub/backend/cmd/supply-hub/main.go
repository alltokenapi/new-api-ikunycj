package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"api-supply-hub/backend/internal/api"
	"api-supply-hub/backend/internal/auth"
	"api-supply-hub/backend/internal/channel"
	"api-supply-hub/backend/internal/config"
	"api-supply-hub/backend/internal/crypto"
	"api-supply-hub/backend/internal/mainsite"
	"api-supply-hub/backend/internal/model"
	"api-supply-hub/backend/internal/scheduler"
	"api-supply-hub/backend/internal/store/sqlite"
	"api-supply-hub/backend/internal/usage"
)

const usageText = `usage: supply-hub [serve|init-admin|migrate] [flags]

commands:
  serve       启动 HTTP 服务与后台调度器（默认命令）
  init-admin  创建超级管理员账号
  migrate     初始化/升级数据库表结构

flags:
  init-admin: --username --password --display
环境变量见 README.md（SUPPLY_ENCRYPTION_KEY 必填才能保存凭证）。
`

func main() {
	cmd := "serve"
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help", "help":
			fmt.Print(usageText)
			return
		}
		if args[0] != "" && args[0][0] != '-' {
			cmd = args[0]
			args = args[1:]
		}
	}
	var err error
	switch cmd {
	case "serve":
		err = runServe(args)
	case "init-admin":
		err = runInitAdmin(args)
	case "migrate":
		err = runMigrate(args)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n%s", cmd, usageText)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

type app struct {
	cfg    *config.Config
	store  *sqlite.Store
	repos  *sqlite.Repos
	cipher *crypto.Cipher
	auth   *auth.Service
	client func(ctx context.Context) (*mainsite.Client, error)
}

func buildApp(cfg *config.Config) (*app, error) {
	st, err := sqlite.Open(cfg.DBDSN)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	repos := sqlite.NewRepos(st)
	cipher := crypto.New(cfg.EncryptionKey)
	a := &app{cfg: cfg, store: st, repos: repos, cipher: cipher}
	a.auth = &auth.Service{Users: repos.Users, Sessions: repos.Sessions, Audits: repos.Audits, Cipher: cipher}
	a.client = a.clientForMainSite
	return a, nil
}

// clientForMainSite 读取唯一主站配置并解密 token 构造客户端。
func (a *app) clientForMainSite(ctx context.Context) (*mainsite.Client, error) {
	ms, err := a.repos.MainSite.Get(ctx)
	if err != nil {
		return nil, err
	}
	if ms.Endpoint == "" {
		return nil, errors.New("主站未配置")
	}
	if ms.AdminTokenEnc == "" {
		return nil, errors.New("主站管理员 token 未配置")
	}
	if !a.cipher.Ready() {
		return nil, crypto.ErrKeyMissing
	}
	tok, err := a.cipher.Decrypt(ms.AdminTokenEnc)
	if err != nil {
		return nil, fmt.Errorf("解密主站 token 失败: %w", err)
	}
	return mainsite.New(ms.Endpoint, tok, ms.AdminUserId, time.Duration(a.cfg.HTTPClientTimeoutSec)*time.Second), nil
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := config.Load()
	a, err := buildApp(cfg)
	if err != nil {
		return err
	}
	defer a.store.Close()

	timeout := time.Duration(cfg.HTTPClientTimeoutSec) * time.Second
	chSvc := &channel.Service{
		Channels: a.repos.Channels, Tests: a.repos.Tests, PushJobs: a.repos.PushJobs,
		Audits: a.repos.Audits, Cipher: a.cipher, Timeout: timeout,
		RetryMax: cfg.PushRetryMax, RetryBaseSec: cfg.PushRetryBaseSec,
		NewMainSiteClient: a.client,
	}
	usageSvc := &usage.Service{
		Channels: a.repos.Channels, Usage: a.repos.Usage, SyncJobs: a.repos.SyncJobs,
		Audits: a.repos.Audits, MainSite: a.repos.MainSite, NewClient: a.client,
	}
	srv := &api.Server{
		Cfg: cfg, Repos: a.repos, Auth: a.auth, Channel: chSvc, Usage: usageSvc,
		Cipher: a.cipher, ClientForMainSite: a.client,
	}
	engine := srv.Router()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sched := &scheduler.Scheduler{
		Channel: chSvc, Usage: usageSvc, Jobs: a.repos.PushJobs, Channels: a.repos.Channels, Settings: a.repos.Settings,
		PullInterval: time.Duration(cfg.UsagePullIntervalSec) * time.Second,
		RetryMax:     cfg.PushRetryMax, RetryBaseSec: cfg.PushRetryBaseSec,
		TickInterval: 15 * time.Second,
	}
	go sched.Run(ctx)

	if !a.cipher.Ready() {
		log.Printf("WARNING: SUPPLY_ENCRYPTION_KEY 未配置或非法，将拒绝保存主站/渠道凭证")
	}
	httpSrv := &http.Server{
		Addr: fmt.Sprintf(":%d", cfg.Port), Handler: engine,
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Printf("supply-hub listening on %s (db=%s)", httpSrv.Addr, cfg.DBDSN)
		errCh <- httpSrv.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func runInitAdmin(args []string) error {
	fs := flag.NewFlagSet("init-admin", flag.ContinueOnError)
	username := fs.String("username", "admin", "超级管理员用户名")
	password := fs.String("password", "", "密码；留空则随机生成并只打印一次")
	display := fs.String("display", "", "显示名")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *username == "" {
		return errors.New("username 不能为空")
	}
	cfg := config.Load()
	a, err := buildApp(cfg)
	if err != nil {
		return err
	}
	defer a.store.Close()
	ctx := context.Background()
	now := time.Now().Unix()
	existing, err := a.repos.Users.GetByUsername(ctx, *username)
	if err != nil {
		return err
	}
	if existing != nil {
		return fmt.Errorf("用户 %q 已存在 (id=%d, role=%s)", *username, existing.Id, existing.Role)
	}
	pw := *password
	generated := false
	if pw == "" {
		pw = auth.RandomPassword()
		generated = true
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	u := &model.User{
		Username: *username, PasswordHash: hash, DisplayName: *display,
		Role: model.RoleSuperAdmin, Status: model.StatusEnabled, CreatedAt: now, UpdatedAt: now,
	}
	if err := a.repos.Users.Create(ctx, u); err != nil {
		return err
	}
	fmt.Printf("super admin created: id=%d username=%s\n", u.Id, u.Username)
	if generated {
		fmt.Printf("password: %s\n", pw)
		fmt.Println("请立即保存该密码；它只显示这一次。")
	}
	return nil
}

func runMigrate(args []string) error {
	cfg := config.Load()
	st, err := sqlite.Open(cfg.DBDSN)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		return err
	}
	fmt.Printf("migrated: %s\n", cfg.DBDSN)
	return nil
}
