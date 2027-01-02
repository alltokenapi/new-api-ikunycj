package usage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"api-supply-hub/backend/internal/mainsite"
	"api-supply-hub/backend/internal/model"
	"api-supply-hub/backend/internal/store/sqlite"
)

func TestUnitsToMicro(t *testing.T) {
	cases := []struct {
		units, per, want int64
	}{
		{0, 500000, 0},
		{500000, 500000, 1_000_000}, // 1 USD
		{1, 500000, 2},              // round(2)
		{250000, 500000, 500_000},   // 0.5 USD
		{1, 3, 333_333},             // round(333333.33)
		{123, 0, 0},                 // invalid perUnit
		{3, 2, 1_500_000},
	}
	for _, c := range cases {
		if got := UnitsToMicro(c.units, c.per); got != c.want {
			t.Errorf("UnitsToMicro(%d,%d)=%d want %d", c.units, c.per, got, c.want)
		}
	}
	if FormatUSD(1_234_567) != "1.234567" || FormatUSD(-500_000) != "-0.500000" {
		t.Errorf("FormatUSD wrong: %s %s", FormatUSD(1_234_567), FormatUSD(-500_000))
	}
}

// 抄表状态机：基线 → 增长 → 幂等 → 回退 → unit_change 暂停 → absent 异常。
func TestPullOneStateMachine(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sqlDB, _ := st.DB.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	repos := sqlite.NewRepos(st)
	now := time.Now().Unix()
	owner := &model.User{Username: "l1", Role: model.RoleSupplierL1, Status: 1}
	_ = repos.Users.Create(ctx, owner)
	ch := &model.Channel{OwnerId: owner.Id, RootL1Id: owner.Id, Name: "c", Type: 1, Status: model.ChannelActive, RemoteChannelId: 10, CreatedAt: now, UpdatedAt: now}
	_ = repos.Channels.Create(ctx, ch)

	var remoteQuota int64 = 1000
	var absent bool
	var perUnit int64 = 500000
	main := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if absent {
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"success":false,"message":"not found"}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"id":10,"used_quota":` + itoa(remoteQuota) + `}}`))
	}))
	defer main.Close()
	cli := mainsite.New(main.URL, "tok", 1, 3*time.Second)
	svc := &Service{Channels: repos.Channels, Usage: repos.Usage, SyncJobs: repos.SyncJobs, MainSite: repos.MainSite}

	// 1. 首次基线，不产生 delta
	sum := &PullSummary{}
	if err := svc.PullOne(ctx, cli, ch, perUnit, sum); err != nil {
		t.Fatal(err)
	}
	if sum.Baseline != 1 || sum.Deltas != 0 {
		t.Fatalf("baseline: %+v", sum)
	}
	// 2. 增长 1000 units @ 500000/u => 2000 micro
	remoteQuota = 2000
	if err := svc.PullOne(ctx, cli, ch, perUnit, sum); err != nil {
		t.Fatal(err)
	}
	if sum.Deltas != 1 {
		t.Fatalf("growth: %+v", sum)
	}
	deltas, total, _ := repos.Usage.ListDeltas(ctx, model.DeltaFilter{})
	if total != 1 || deltas[0].DeltaUnits != 1000 || deltas[0].DeltaMicro != 2000 {
		t.Fatalf("delta row: total=%d %+v", total, deltas)
	}
	// 3. 相同 used_quota 不产生新 delta
	if err := svc.PullOne(ctx, cli, ch, perUnit, sum); err != nil {
		t.Fatal(err)
	}
	if sum.Deltas != 1 {
		t.Fatalf("no-change should not add delta: %+v", sum)
	}
	// 4. 回退：记异常，state 不回退
	remoteQuota = 1500
	if err := svc.PullOne(ctx, cli, ch, perUnit, sum); err != nil {
		t.Fatal(err)
	}
	if sum.Issues != 1 {
		t.Fatalf("regress issue not counted: %+v", sum)
	}
	state, _ := repos.Usage.GetState(ctx, ch.Id)
	if state.LastUsedQuota != 2000 {
		t.Fatalf("state regressed: %d", state.LastUsedQuota)
	}
	issues, _, _ := repos.Usage.ListIssues(ctx, nil, model.IssueStateOpen, 0, 10)
	if len(issues) != 1 || issues[0].Kind != model.IssueRegress {
		t.Fatalf("issues: %+v", issues)
	}
	// 5. unit_change：quota_per_unit 变化 → 记异常并暂停入账
	remoteQuota = 3000
	if err := svc.PullOne(ctx, cli, ch, perUnit*2, sum); err != nil {
		t.Fatal(err)
	}
	if sum.Issues != 2 || sum.Deltas != 1 {
		t.Fatalf("unit_change: %+v", sum)
	}
	state, _ = repos.Usage.GetState(ctx, ch.Id)
	if state.IssueKind != model.IssueUnitChange {
		t.Fatalf("state issue kind=%q", state.IssueKind)
	}
	// 6. 恢复原单位后可继续入账（增量 3000-2000=1000）
	if err := svc.PullOne(ctx, cli, ch, perUnit, sum); err != nil {
		t.Fatal(err)
	}
	if sum.Deltas != 2 {
		t.Fatalf("after unit restored: %+v", sum)
	}
	// 7. absent：主站渠道 404 → 记异常，不入账
	absent = true
	if err := svc.PullOne(ctx, cli, ch, perUnit, sum); err != nil {
		t.Fatal(err)
	}
	if sum.Issues != 3 {
		t.Fatalf("absent issue: %+v", sum)
	}
	// 8. 去重：同一 channel,to=3000 的 delta 不可重复插入
	all, _, _ := repos.Usage.ListDeltas(ctx, model.DeltaFilter{})
	dup := *all[0]
	dup.Id = 0
	inserted, err := repos.Usage.InsertDelta(ctx, &dup)
	if err != nil {
		t.Fatal(err)
	}
	if inserted {
		t.Fatalf("duplicate delta should be ignored by unique key (channel_id, to_units, period_end)")
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [24]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
