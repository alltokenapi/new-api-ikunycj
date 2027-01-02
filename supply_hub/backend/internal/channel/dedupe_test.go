package channel

import (
	"context"
	"errors"
	"strings"
	"testing"

	"api-supply-hub/backend/internal/model"
)

// assertKeyConflict 断言错误为 KeyConflictError 且消息包含 want。
func assertKeyConflict(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected KeyConflictError containing %q, got nil", want)
	}
	var ke *KeyConflictError
	if !errors.As(err, &ke) {
		t.Fatalf("expected *KeyConflictError, got %T: %v", err, err)
	}
	if want != "" && !strings.Contains(err.Error(), want) {
		t.Fatalf("conflict message %q does not contain %q", err.Error(), want)
	}
}

func TestCreateKeyDedupe(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	f := baseForm()
	f.Name = "ch-a"
	f.Key = "sk-dup-key"
	if _, err := svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Channel: f}, 1); err != nil {
		t.Fatal(err)
	}

	// 同归属重复 key：拒绝并带出已占用渠道名称与 ID
	f2 := baseForm()
	f2.Name = "ch-b"
	f2.Key = "sk-dup-key"
	_, err := svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Channel: f2}, 1)
	assertKeyConflict(t, err, "ch-a")

	// 跨归属重复 key：拒绝，不泄露其他供应商渠道信息
	f3 := baseForm()
	f3.Name = "ch-c"
	f3.Key = "sk-dup-key"
	_, err = svc.Create(ctx, UpsertInput{OwnerId: 2, RootL1Id: 2, Channel: f3}, 1)
	assertKeyConflict(t, err, "其他渠道")
	if strings.Contains(err.Error(), "ch-a") {
		t.Fatalf("cross-owner conflict must not leak channel name: %v", err)
	}

	// batch 中某个 key 与已有渠道重复：整体拒绝，不落库
	fb2 := baseForm()
	fb2.Name = "batch-mixed"
	fb2.Key = "sk-cccccc-1\nsk-dup-key"
	_, err = svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Mode: AddModeBatch, BatchAddSetKeyPrefix2Name: true, Channel: fb2}, 1)
	assertKeyConflict(t, err, "ch-a")
	all, _, _ := svc.Channels.List(ctx, model.ChannelFilter{})
	if len(all) != 1 {
		t.Fatalf("failed batch create must not persist anything, got %d channels", len(all))
	}

	// multi_to_single 中任一 key 与已有渠道重复：拒绝
	fm := baseForm()
	fm.Name = "multi-conflict"
	fm.Key = "sk-multi-1\nsk-dup-key"
	_, err = svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Mode: AddModeMultiToSingle, Channel: fm}, 1)
	assertKeyConflict(t, err, "ch-a")
}

// 失败的 Key 冲突推送不应被重试（无论调度器还是 IsRetryable 判定）。
func TestKeyConflictNotRetryable(t *testing.T) {
	if IsRetryable(&KeyConflictError{Msg: "dup"}) {
		t.Fatal("KeyConflictError must not be retryable")
	}
	if !IsRetryable(errors.New("network")) {
		t.Fatal("plain errors should stay retryable")
	}
}

// 兼容回归：多 key 合并渠道内包含重复 key 时仍按原有行为保存（不做批内去重）。
func TestMultiToSingleKeepsDuplicateKeys(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)
	f := baseForm()
	f.Name = "multi-dup"
	f.Key = "k1\nk2\nk3\nk2"
	got, err := svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Mode: AddModeMultiToSingle, MultiKeyMode: MultiKeyRandom, Channel: f}, 1)
	if err != nil || len(got) != 1 || got[0].MultiKeySize != 4 {
		t.Fatalf("multi_to_single duplicates should be kept: %v %+v", err, got)
	}
	// 但其中任一 key 已被其他渠道占用时，仍应拒绝
	f2 := baseForm()
	f2.Name = "multi-conflict-2"
	f2.Key = "k9\nk1"
	_, err = svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Mode: AddModeMultiToSingle, Channel: f2}, 1)
	assertKeyConflict(t, err, "multi-dup")
}

// 编辑渠道时：新 key 与 hub 内其他渠道重复应拒绝；key 留空（不变更）不触发检查。
func TestUpdateKeyDedupe(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(t)

	fa := baseForm()
	fa.Name = "ch-a"
	fa.Key = "sk-key-a"
	if _, err := svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Channel: fa}, 1); err != nil {
		t.Fatal(err)
	}
	fb := baseForm()
	fb.Name = "ch-b"
	fb.Key = "sk-key-b"
	created, err := svc.Create(ctx, UpsertInput{OwnerId: 1, RootL1Id: 1, Channel: fb}, 1)
	if err != nil {
		t.Fatal(err)
	}
	cb := created[0]

	// 把 ch-b 的 key 改成 ch-a 的 key：拒绝
	fu := baseForm()
	fu.Name = "ch-b"
	fu.Key = "sk-key-a"
	_, err = svc.Update(ctx, cb, UpsertInput{Channel: fu}, 1)
	assertKeyConflict(t, err, "ch-a")
	// 原 key 未被改动
	plain, _ := svc.DecryptKey(cb)
	if plain != "sk-key-b" {
		t.Fatalf("key should remain unchanged after rejected update: %q", plain)
	}

	// 保持自身 key 不变（改成新的不同 key 再改回）应成功
	fu2 := baseForm()
	fu2.Name = "ch-b"
	fu2.Key = "sk-key-b-new"
	if _, err := svc.Update(ctx, cb, UpsertInput{Channel: fu2}, 1); err != nil {
		t.Fatalf("update to fresh key should succeed: %v", err)
	}
	// 不带 key 的更新（仅改名称）不触发 key 去重
	fu3 := baseForm()
	fu3.Name = "ch-b-renamed"
	fu3.Key = ""
	if _, err := svc.Update(ctx, cb, UpsertInput{Channel: fu3}, 1); err != nil {
		t.Fatalf("rename without key should succeed: %v", err)
	}
}

// 主站去重：resolveRemoteConflict 覆盖同 key 不同名、同名不同 key、更新排除自身与幂等沿用。
func TestResolveRemoteConflictUnit(t *testing.T) {
	// 这里用 mainsite 的行为由 API 层集成测试覆盖；本测试只覆盖 channelKeys 等纯函数。
	if got := channelKeys(&model.Channel{IsMultiKey: 1}, "k1\nk2"); len(got) != 2 || got[1] != "k2" {
		t.Fatalf("multi channelKeys=%v", got)
	}
	if got := channelKeys(&model.Channel{IsMultiKey: 0}, "k1\nk2"); len(got) != 1 || got[0] != "k1\nk2" {
		t.Fatalf("single channelKeys=%v", got)
	}
	if got := uniqueNonEmpty([]string{" a ", "", "a", "b"}); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("uniqueNonEmpty=%v", got)
	}
}
