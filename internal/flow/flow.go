// Package flow 编排一次文件哈希计算的完整流程：主计算 → 剪贴板候选补算 /
// 裸哈希依次匹配（命中即停）→ 汇总结果与比对。命令行版与 Windows GUI 共用，
// 保证两者在补算策略、轮次划分与匹配口径上行为一致。
package flow

import (
	"strings"

	"github.com/Ausli/file-hasher/internal/clipboard"
	"github.com/Ausli/file-hasher/internal/compute"
	"github.com/Ausli/file-hasher/internal/hashing"
)

// Round 描述一轮计算：首轮是请求/默认算法的主计算，后续轮次来自剪贴板补算调度。
type Round struct {
	Initial    bool     // 首轮主计算
	Algorithms []string // 本轮要计算的算法（已去重）
	Explicit   []string // 本轮中因剪贴板带算法前缀而补算的算法
	Bare       []string // 本轮中裸十六进制依次匹配推进的算法
	Index      int      // 补算轮次（从 1 开始）；首轮为 0
	Total      int      // 预计补算总轮数；首轮为 0
}

// Options 是 Run 的参数。
type Options struct {
	Path       string
	FileSize   int64 // 已知文件大小；未知传 -1
	Algorithms []string
	ChunkSize  int
	// NewState 创建算法状态；nil 时使用 hashing.NewState（AVX2 汇编 + Go 标准库）。
	NewState func(name string) (hashing.State, error)
	// Candidates 在首轮主计算结束后调用，返回剪贴板候选（nil 表示不做剪贴板补算/比对）。
	// 调用方可在首轮计算期间并发读取并解析剪贴板，在这里等待结果；首轮失败时不会被调用。
	Candidates func() []clipboard.Candidate
	// OnRound 每轮计算开始前调用（可选）；首轮 Initial=true。
	OnRound func(Round)
	// OnProgress 每轮内累计已读字节回调（可选），每轮从 0 重新计数。
	OnProgress func(done int64)
}

// Outcome 是流程产出：Results 按计算顺序包含各轮结果（含补算），
// Computed 只含成功结果（算法 → 大写十六进制），Attempted 含已尝试过的算法（含失败），
// Matched 是与剪贴板一致的算法集合，Candidates 是实际使用的剪贴板候选。
type Outcome struct {
	Results    []compute.Result
	Computed   map[string]string
	Attempted  map[string]bool
	Matched    map[string]bool
	Candidates []clipboard.Candidate
}

// Run 执行主计算与剪贴板补算/依次匹配。某一轮读取/计算失败时停止并返回错误，
// 同时返回此前已完成轮次的结果（首轮失败时 Results 为空）。
func Run(opts Options) (Outcome, error) {
	out := Outcome{
		Computed:  make(map[string]string),
		Attempted: make(map[string]bool),
		Matched:   make(map[string]bool),
	}
	runRound := func(r Round) error {
		if opts.OnRound != nil {
			opts.OnRound(r)
		}
		for _, a := range r.Algorithms {
			out.Attempted[a] = true
		}
		res, err := compute.File(compute.Options{
			Path:       opts.Path,
			FileSize:   opts.FileSize,
			Algorithms: r.Algorithms,
			ChunkSize:  opts.ChunkSize,
			NewState:   opts.NewState,
			Progress:   opts.OnProgress,
		})
		if err != nil {
			return err
		}
		out.Results = append(out.Results, res...)
		for _, item := range res {
			if item.Err == nil {
				out.Computed[item.Name] = strings.ToUpper(item.Hex)
			}
		}
		return nil
	}

	if err := runRound(Round{Initial: true, Algorithms: opts.Algorithms}); err != nil {
		return out, err
	}
	if opts.Candidates != nil {
		out.Candidates = opts.Candidates()
	}
	matcher := clipboard.NewMatcher(out.Candidates, out.Computed, out.Attempted)
	for {
		step := matcher.Next()
		if step.Empty() {
			break
		}
		err := runRound(Round{
			Algorithms: step.Algorithms,
			Explicit:   step.Explicit,
			Bare:       step.Bare,
			Index:      step.Round,
			Total:      step.Total,
		})
		if err != nil {
			out.Matched = clipboard.Match(out.Candidates, out.Computed)
			return out, err
		}
	}
	out.Matched = clipboard.Match(out.Candidates, out.Computed)
	return out, nil
}
