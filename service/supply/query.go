package supply

import (
	"fmt"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/model"
)

// UsageSummaryItem 账单汇总行（group_by 维度）。
type UsageSummaryItem struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	DeltaUnits int64  `json:"delta_units"`
	DeltaMicro int64  `json:"delta_micro"`
	USD        string `json:"usd"`
	Readings   int64  `json:"readings"`
}

// UsageSummary 汇总结果。
type UsageSummary struct {
	GroupBy    string             `json:"group_by"`
	From       string             `json:"from"`
	To         string             `json:"to"`
	Items      []UsageSummaryItem `json:"items"`
	DeltaUnits int64              `json:"delta_units"`
	DeltaMicro int64              `json:"delta_micro"`
	USD        string             `json:"usd"`
}

func normalizeDay(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return "", fmt.Errorf("日期格式应为 YYYY-MM-DD: %s", s)
	}
	return t.UTC().Format("2006-01-02"), nil
}

func formatMicroUSD(micro int64) string {
	sign := ""
	if micro < 0 {
		sign = "-"
		micro = -micro
	}
	whole := micro / 1_000_000
	frac := micro % 1_000_000
	return fmt.Sprintf("%s%d.%06d", sign, whole, frac)
}

// QueryUsageSummary 按 day/upstream/binding/supplier 汇总日表，日期为 UTC 的 YYYY-MM-DD。
func QueryUsageSummary(groupBy, from, to string, upstreamId, supplierUserId, bindingId int64) (*UsageSummary, error) {
	switch groupBy {
	case "", "day":
		groupBy = "day"
	case "upstream", "binding", "supplier":
	default:
		return nil, fmt.Errorf("不支持的 group_by: %s（可选 day/upstream/binding/supplier）", groupBy)
	}
	fromDay, err := normalizeDay(from)
	if err != nil {
		return nil, err
	}
	toDay, err := normalizeDay(to)
	if err != nil {
		return nil, err
	}
	rows, err := model.SumSupplyUsageDaily(groupBy, fromDay, toDay, upstreamId, supplierUserId, bindingId)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(rows))
	for _, r := range rows {
		keys = append(keys, r.Key)
	}
	labels := resolveSummaryLabels(groupBy, keys)
	out := &UsageSummary{
		GroupBy: groupBy,
		From:    fromDay,
		To:      toDay,
		Items:   make([]UsageSummaryItem, 0, len(rows)),
	}
	for _, r := range rows {
		out.Items = append(out.Items, UsageSummaryItem{
			Key:        r.Key,
			Label:      summaryLabel(groupBy, r.Key, labels),
			DeltaUnits: r.DeltaUnits,
			DeltaMicro: r.DeltaMicro,
			USD:        formatMicroUSD(r.DeltaMicro),
			Readings:   r.Readings,
		})
		out.DeltaUnits += r.DeltaUnits
		out.DeltaMicro += r.DeltaMicro
	}
	out.USD = formatMicroUSD(out.DeltaMicro)
	return out, nil
}

// resolveSummaryLabels 为各汇总维度批量解析展示名称；查询失败时返回空 map，由调用方回退到 #<key>。
func resolveSummaryLabels(groupBy string, keys []string) map[string]string {
	labels := make(map[string]string, len(keys))
	if len(keys) == 0 || groupBy == "day" || groupBy == "" {
		return labels
	}
	switch groupBy {
	case "upstream":
		list, err := model.ListSupplyUpstreams()
		if err == nil {
			for _, u := range list {
				if u.Name != "" {
					labels[strconv.FormatInt(u.Id, 10)] = u.Name
				}
			}
		}
	case "binding":
		list, err := model.ListSupplyBindings(0, nil)
		if err == nil {
			for _, b := range list {
				if b.RemoteName != "" {
					labels[strconv.FormatInt(b.Id, 10)] = b.RemoteName
				}
			}
		}
	case "supplier":
		list, err := model.ListSupplySuppliers()
		if err == nil {
			for _, p := range list {
				if p.UserId <= 0 {
					continue
				}
				name := ""
				if u, err := model.GetUserById(int(p.UserId), false); err == nil && u != nil {
					name = u.Username
					if name == "" {
						name = u.DisplayName
					}
				}
				if name == "" {
					name = p.Remark
				}
				if name != "" {
					labels[strconv.FormatInt(p.UserId, 10)] = name
				}
			}
		}
	}
	return labels
}

// summaryLabel 计算汇总行展示名称：day 用日期本身，未分配（key=0）留空，其余找不到时回退到 #<key>。
func summaryLabel(groupBy, key string, labels map[string]string) string {
	if groupBy == "day" || groupBy == "" {
		return key
	}
	if label, ok := labels[key]; ok {
		return label
	}
	if key == "" || key == "0" {
		return ""
	}
	return "#" + key
}
