package chart

// ToggleSelection 单击替换选中；additive 时加选 / 取消。
func ToggleSelection(current []string, id string, additive bool) []string {
	if !additive {
		if len(current) == 1 && current[0] == id {
			return current
		}
		return []string{id}
	}
	idx := indexOfStr(current, id)
	if idx >= 0 {
		out := make([]string, 0, len(current)-1)
		out = append(out, current[:idx]...)
		out = append(out, current[idx+1:]...)
		return out
	}
	return append(append([]string{}, current...), id)
}

func indexOfStr(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

// IDItem 是只带 id 的通用条目（对应 withoutIds 的泛型）。
type IDItem struct {
	ID string
}

// WithoutIDs 删除指定 id；ids 为空时原样返回。
func WithoutIDs(items []IDItem, ids []string) []IDItem {
	if len(ids) == 0 {
		return items
	}
	out := make([]IDItem, 0, len(items))
	for _, it := range items {
		if indexOfStr(ids, it.ID) < 0 {
			out = append(out, it)
		}
	}
	return out
}

// WithoutIDsInGroups 从各组删除指定 id，删完不足 minLen 的组直接移除。
func WithoutIDsInGroups(groups [][]string, ids []string, minLen int) [][]string {
	if len(ids) == 0 {
		return groups
	}
	out := make([][]string, 0, len(groups))
	for _, g := range groups {
		ng := make([]string, 0, len(g))
		for _, x := range g {
			if indexOfStr(ids, x) < 0 {
				ng = append(ng, x)
			}
		}
		if len(ng) >= minLen {
			out = append(out, ng)
		}
	}
	return out
}

// AddChain 新增一条 chain：已在别的链里的音符先摘出来，再整组加入；少于 minLen 的组丢弃。
func AddChain(groups [][]string, group []string, minLen int) [][]string {
	in := make(map[string]bool, len(group))
	for _, id := range group {
		in[id] = true
	}
	out := make([][]string, 0, len(groups)+1)
	for _, g := range groups {
		ng := make([]string, 0, len(g))
		for _, id := range g {
			if !in[id] {
				ng = append(ng, id)
			}
		}
		if len(ng) >= minLen {
			out = append(out, ng)
		}
	}
	if len(group) >= minLen {
		out = append(out, append([]string{}, group...))
	}
	return out
}

// DuplicateChainNotes 返回同时出现在多条 chain 里的重复 id（首次重复的顺序）。
func DuplicateChainNotes(groups [][]string) []string {
	seen := make(map[string]bool)
	dupSet := make(map[string]bool)
	out := []string{}
	for _, g := range groups {
		for _, id := range g {
			if seen[id] {
				if !dupSet[id] {
					dupSet[id] = true
					out = append(out, id)
				}
			} else {
				seen[id] = true
			}
		}
	}
	return out
}