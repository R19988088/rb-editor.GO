package chart

import (
	"sort"
	"strconv"
	"strings"
)

// ChainPlan 是 chain 规划结果。
type ChainPlan struct {
	Ok     bool
	Group  []string
	Relane map[string]float64
	Error  string
}

// PlanChain 规划一条 chain：所有成员必须在同一条轨道上。
func PlanChain(notes []MNote, ids []string) ChainPlan {
	byID := make(map[string]*MNote, len(notes))
	for i := range notes {
		byID[notes[i].ID] = &notes[i]
	}
	members := make([]*MNote, 0, len(ids))
	for _, id := range ids {
		if n, ok := byID[id]; ok {
			members = append(members, n)
		}
	}
	sort.SliceStable(members, func(a, b int) bool {
		if members[a].Time != members[b].Time {
			return members[a].Time < members[b].Time
		}
		return members[a].Lane < members[b].Lane
	})
	if len(members) < 2 {
		return ChainPlan{Ok: false, Group: []string{}, Relane: map[string]float64{}, Error: "chain 至少需要两颗音符"}
	}
	laneSet := map[int]bool{}
	for _, m := range members {
		if !m.IsRandom() {
			laneSet[int(m.Lane)] = true
		}
	}
	lanes := make([]int, 0, len(laneSet))
	for l := range laneSet {
		lanes = append(lanes, l)
	}
	sort.Ints(lanes)
	if len(lanes) > 1 {
		parts := make([]string, len(lanes))
		for i, l := range lanes {
			parts[i] = strconv.Itoa(l + 1)
		}
		return ChainPlan{
			Ok:     false,
			Group:  []string{},
			Relane: map[string]float64{},
			Error:  "chain 必须同轨：选中的非随机音符在 " + strings.Join(parts, "、") + " 轨",
		}
	}
	lane := members[0].Lane
	if len(lanes) == 1 {
		lane = float64(lanes[0])
	}
	relane := map[string]float64{}
	group := make([]string, 0, len(members))
	for _, n := range members {
		group = append(group, n.ID)
		if n.IsRandom() && n.Lane != lane {
			relane[n.ID] = lane
		}
	}
	return ChainPlan{Ok: true, Group: group, Relane: relane}
}