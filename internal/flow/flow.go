// Package flow 编排一次文件哈希计算的完整流程：主计算 → 剪贴板候选补算 /
// 裸哈希依次匹配（命中即停）→ 汇总结果与比对。命令行版与 Windows GUI 共用，
// 保证两者在补算策略、轮次划分、剪贴板读取时机与匹配口径上行为一致。
//
// CLI 与 GUI 只通过本包消费计算与比对结果：CLI 渲染终端文本，GUI 渲染窗口内容，
// 两者都不再自行读取剪贴板、调度补算或判断匹配。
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
	// ReadClipboard 读取剪贴板文本，与首轮主计算并发执行；NoClipboard 为 true
	// 或 ReadClipboard 为 nil 时不做剪贴板读取与对比。
	ReadClipboard func() (string, error)
	NoClipboard   bool
	// OnRound 每轮计算开始前调用（可选）；首轮 Initial=true。
	OnRound func(Round)
	// OnProgress 每轮内累计已读字节回调（可选），每轮从 0 重新计数。
	OnProgress func(done int64)
}

// ClipboardReport 是一次运行中剪贴板读取与核对的结构化结果，供展示层直接渲染。
type ClipboardReport struct {
	Disabled   bool                  // 未启用剪贴板读取（NoClipboard 或未提供 ReadClipboard）
	Checked    bool                  // 已完成读取/解析；ReadErr / Candidates 有效（首轮失败时可能为 false）
	ReadErr    error                 // 读取剪贴板失败
	Candidates []clipboard.Candidate // 解析出的候选
	Results    []clipboard.Result    // 逐候选核对结果（顺序与 Candidates 一致）
	Matched    map[string]bool       // 与剪贴板一致的算法集合
}

// BareAlgos 返回裸十六进制候选对应的同长度候选算法（去重、保持出现顺序）。
func (r ClipboardReport) BareAlgos() []string {
	return clipboard.BareCandidateAlgos(r.Candidates)
}

// Outcome 是流程产出：Results 按计算顺序包含各轮结果（含补算），
// Computed 只含成功结果（算法 → 大写十六进制），Attempted 含已尝试过的算法（含失败）。
// 剪贴板比对信息集中在 Clipboard；Failed 是失败轮次尚未产出结果的算法。
type Outcome struct {
	Results   []compute.Result
	Computed  map[string]string
	Attempted map[string]bool
	Clipboard ClipboardReport
	Failed    []string
}

// Row 是展示层使用的一行结果（算法名 + 摘要/错误 + 是否与剪贴板一致）。
type Row struct {
	Name    string
	Hex     string
	Err     error
	Matched bool
}

// Rows 按计算顺序返回已完成计算的结果行；失败轮次的算法见 Outcome.Failed。
func (o Outcome) Rows() []Row {
	rows := make([]Row, 0, len(o.Results))
	for _, r := range o.Results {
		rows = append(rows, Row{
			Name:    r.Name,
			Hex:     r.Hex,
			Err:     r.Err,
			Matched: o.Clipboard.Matched[r.Name],
		})
	}
	return rows
}

// Run 执行主计算与剪贴板补算/依次匹配。某一轮读取/计算失败时停止并返回错误，
// 同时返回此前已完成轮次的结果（首轮失败时 Results 为空）、失败轮次的算法（Failed）
// 以及基于已有结果计算的剪贴板核对报告。
func Run(opts Options) (Outcome, error) {
	out := Outcome{
		Computed:  make(map[string]string),
		Attempted: make(map[string]bool),
		Clipboard: ClipboardReport{Matched: make(map[string]bool)},
	}

	type clipResult struct {
		cands []clipboard.Candidate
		err   error
	}
	var clipCh chan clipResult
	if opts.NoClipboard || opts.ReadClipboard == nil {
		out.Clipboard.Disabled = true
	} else {
		// 与首轮主计算并发：Windows 上打开剪贴板可能重试，Unix 上可能要 fork 外部工具，
		// 这些延迟通常可以完全被计算时间遮住。带缓冲通道保证首轮失败提前返回时
		// 后台 goroutine 仍能写入并退出，不会泄漏。
		clipCh = make(chan clipResult, 1)
		go func() {
			text, err := opts.ReadClipboard()
			if err != nil {
				clipCh <- clipResult{err: err}
				return
			}
			clipCh <- clipResult{cands: clipboard.Parse(text)}
		}()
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
			out.Failed = append([]string(nil), r.Algorithms...)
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
	finalizeClipboard := func() {
		out.Clipboard.Results = clipboard.Compare(out.Clipboard.Candidates, out.Computed)
		out.Clipboard.Matched = clipboard.Match(out.Clipboard.Candidates, out.Computed)
	}

	if err := runRound(Round{Initial: true, Algorithms: opts.Algorithms}); err != nil {
		return out, err
	}
	if clipCh != nil {
		cr := <-clipCh
		out.Clipboard.Checked = true
		out.Clipboard.ReadErr = cr.err
		out.Clipboard.Candidates = cr.cands
	}
	matcher := clipboard.NewMatcher(out.Clipboard.Candidates, out.Computed, out.Attempted)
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
			finalizeClipboard()
			return out, err
		}
	}
	finalizeClipboard()
	return out, nil
}
