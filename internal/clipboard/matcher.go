package clipboard

import "strings"

// Step 是剪贴板依次匹配的一轮补算。
type Step struct {
	Algorithms []string // 本轮要补算的算法（去重，保持候选出现顺序）
	Bare       []string // 其中属于裸十六进制候选依次匹配的算法（每个候选本轮推进一个，按常见度）
	Explicit   []string // 其中属于带算法前缀候选、但尚未计算的算法
	Round      int      // 当前轮次（从 1 开始）
	Total      int      // 预计总轮数（最多需要几轮）
}

// Empty 报告本轮是否没有需要补算的算法（所有候选都已匹配或已尝试完）。
func (s Step) Empty() bool { return len(s.Algorithms) == 0 }

// Matcher 是剪贴板候选的依次匹配调度器：
//   - 带算法前缀的候选：算法未计算时直接补算该算法；
//   - 裸十六进制候选：同长度有多个算法（如 64 位 = SHA256 / SHA3-256 / BLAKE3）时，
//     先看已算候选是否匹配，未匹配则按常见度每轮推进一个尚未计算的候选算法，
//     命中即不再尝试后面的算法。
//
// computed（算法 → 大写十六进制）与 attempted（已尝试过的算法，含计算失败的）由调用方维护并共享引用：
// 每轮把补算结果并入 computed、把本轮算法标进 attempted，再调用 Next 获取下一轮。
type Matcher struct {
	cands     []Candidate
	computed  map[string]string
	attempted map[string]bool
	round     int
}

// NewMatcher 创建调度器；computed / attempted 为 nil 时会新建空 map。
func NewMatcher(cands []Candidate, computed map[string]string, attempted map[string]bool) *Matcher {
	if computed == nil {
		computed = make(map[string]string)
	}
	if attempted == nil {
		attempted = make(map[string]bool)
	}
	return &Matcher{cands: cands, computed: computed, attempted: attempted}
}

// Next 返回本轮需要补算的算法；返回的 Step.Empty() 为 true 表示全部候选都已匹配或尝试完。
func (m *Matcher) Next() Step {
	var step Step
	bareSeen := make(map[string]bool)
	explicitSeen := make(map[string]bool)
	maxRemaining := 0 // 本轮之后，未决裸候选最多还需要几轮

	for _, c := range m.cands {
		if c.Algo == "" {
			continue
		}
		if c.Bare {
			if c.matches(m.computed) {
				continue
			}
			next := ""
			remaining := 0
			for _, a := range c.Algorithms() {
				if m.attempted[a] {
					continue
				}
				remaining++
				if next == "" {
					next = a
				}
			}
			if next == "" {
				continue // 同长度候选已全部尝试且不匹配
			}
			if !bareSeen[next] {
				bareSeen[next] = true
				step.Bare = append(step.Bare, next)
				step.Algorithms = appendUnique(step.Algorithms, next)
			}
			if remaining-1 > maxRemaining {
				maxRemaining = remaining - 1
			}
			continue
		}
		if !m.attempted[c.Algo] && !explicitSeen[c.Algo] {
			explicitSeen[c.Algo] = true
			step.Explicit = append(step.Explicit, c.Algo)
			step.Algorithms = appendUnique(step.Algorithms, c.Algo)
		}
	}
	if len(step.Algorithms) == 0 {
		return Step{}
	}
	m.round++
	step.Round = m.round
	step.Total = m.round + maxRemaining
	return step
}

// matches 报告候选的任一候选算法是否已算出与剪贴板一致的值。
func (c Candidate) matches(computed map[string]string) bool {
	for _, a := range c.Algorithms() {
		if v := computed[a]; v != "" && strings.EqualFold(v, c.Hex) {
			return true
		}
	}
	return false
}

func appendUnique(list []string, s string) []string {
	for _, v := range list {
		if v == s {
			return list
		}
	}
	return append(list, s)
}
