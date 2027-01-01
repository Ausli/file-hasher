package checksum

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/Ausli/file-hasher/internal/compute"
	"github.com/Ausli/file-hasher/internal/hashing"
)

const defaultChunkBytes = 4 << 20

// 批量模式下不超过该大小且不超过一个分块的文件同步内联计算，避免每文件调度开销。
const inlineSmallFileLimit = 256 << 10

// Failure 是生成/读取某个文件时的失败记录。
type Failure struct {
	Path string
	Err  error
}

// GeneratedHash 是单个文件在某一种算法下的生成结果。
type GeneratedHash struct {
	Algorithm string // 归一化后的算法规范名
	Hex       string // 大写十六进制
	Line      string // 已格式化的清单行（不含换行）
}

// GeneratedFile 是生成模式中单个文件的产出，Hashes 按请求算法顺序排列。
type GeneratedFile struct {
	Path    string // 写入清单的路径（相对清单目录，/ 分隔）
	AbsPath string
	Hashes  []GeneratedHash
}

// GenerateResult 是生成模式的汇总结果。
type GenerateResult struct {
	Files      []GeneratedFile
	Failures   []Failure
	TotalBytes int64
}

// GenerateOptions 是 Generate 的参数。
type GenerateOptions struct {
	Inputs     []string // 输入文件或目录；目录递归遍历
	OutputPath string   // 输出校验文件路径；空表示写标准输出（基准目录为当前目录）
	Algorithms []string // 算法列表；每个文件只读一次并并行计算全部算法
	ChunkBytes int
	Jobs       int // 并发文件数；0 表示自动（min(CPU核数, 8)）
}

// Generate 展开输入并计算多文件摘要，返回按输入顺序排列的清单行。
// 每个文件只调用一次 compute.File（单读线程 + 每算法工作线程）计算全部算法，
// 同一文件的清单行按请求算法顺序排列。
// 单个文件读取失败不会中止其它文件的计算，而是记录到 Failures，由调用方决定是否写出清单。
func Generate(opts GenerateOptions) (GenerateResult, error) {
	algs, err := hashing.NormalizeAlgorithmList(opts.Algorithms)
	if err != nil {
		return GenerateResult{}, err
	}
	chunk := opts.ChunkBytes
	if chunk <= 0 {
		chunk = defaultChunkBytes
	}

	cwd, err := os.Getwd()
	if err != nil {
		return GenerateResult{}, err
	}
	// 基准目录与条目路径必须统一到真实路径表示：macOS 的 /var → /private/var、
	// Windows 的 8.3 短名（RUNNER~1）与长名混用会让 filepath.Rel 算出假的 ../.. 相对路径。
	baseDir := evalPath(cwd)
	exclude := ""
	if opts.OutputPath != "" {
		absOut, err := filepath.Abs(opts.OutputPath)
		if err != nil {
			return GenerateResult{}, err
		}
		baseDir = evalPath(filepath.Dir(absOut))
		exclude = filepath.Join(baseDir, filepath.Base(absOut))
	}

	entries, err := collectFiles(opts.Inputs, exclude)
	if err != nil {
		return GenerateResult{}, err
	}
	if len(entries) == 0 {
		return GenerateResult{}, errors.New("未找到可计算的文件（输入为空目录，或只有被排除的输出文件）")
	}

	recorded := make([]string, len(entries))
	for i, entry := range entries {
		rel, rerr := filepath.Rel(baseDir, entry.path)
		if rerr != nil {
			rel = entry.path
		}
		recorded[i] = filepath.ToSlash(rel)
	}

	results := make([][]compute.Result, len(entries))
	errs := make([]error, len(entries))
	sizes := make([]int64, len(entries))
	pool := compute.NewBufferPool()
	parallel(len(entries), resolveWorkers(opts.Jobs, len(entries)), func(i int) {
		path := entries[i].path
		size := entries[i].size
		if !entries[i].sizeKnown {
			info, err := os.Stat(path)
			if err != nil {
				errs[i] = err
				return
			}
			if !info.Mode().IsRegular() {
				errs[i] = errors.New("不是普通文件")
				return
			}
			size = info.Size()
		}
		sizes[i] = size
		res, err := compute.File(compute.Options{
			Path:        path,
			FileSize:    size,
			Algorithms:  algs,
			ChunkSize:   chunk,
			Buffers:     pool,
			InlineLimit: inlineSmallFileLimit,
		})
		if err != nil {
			errs[i] = err
			return
		}
		if len(res) != len(algs) {
			errs[i] = errors.New("计算结果数量异常")
			return
		}
		for _, r := range res {
			if r.Err != nil {
				errs[i] = fmt.Errorf("%s: %w", r.Name, r.Err)
				return
			}
		}
		results[i] = res
	})

	var out GenerateResult
	for i := range entries {
		if errs[i] != nil {
			out.Failures = append(out.Failures, Failure{Path: entries[i].path, Err: errs[i]})
			continue
		}
		hexByAlgo := make(map[string]string, len(results[i]))
		for _, r := range results[i] {
			hexByAlgo[r.Name] = r.Hex
		}
		hashes := make([]GeneratedHash, 0, len(algs))
		failed := false
		for _, algo := range algs {
			hex, ok := hexByAlgo[algo]
			if !ok {
				out.Failures = append(out.Failures, Failure{Path: entries[i].path, Err: fmt.Errorf("未得到算法 %s 的摘要", algo)})
				failed = true
				break
			}
			line, err := FormatLine(algo, hex, recorded[i])
			if err != nil {
				out.Failures = append(out.Failures, Failure{Path: entries[i].path, Err: err})
				failed = true
				break
			}
			hashes = append(hashes, GeneratedHash{Algorithm: algo, Hex: hex, Line: line})
		}
		if failed {
			continue
		}
		out.TotalBytes += sizes[i]
		out.Files = append(out.Files, GeneratedFile{
			Path:    recorded[i],
			AbsPath: entries[i].path,
			Hashes:  hashes,
		})
	}
	return out, nil
}

// collectedFile 是展开后的待计算文件；size 在目录枚举/初始 stat 时顺带取得，避免 worker 再 stat。
type collectedFile struct {
	path      string
	size      int64
	sizeKnown bool
}

// collectFiles 展开输入列表并顺带记录已知大小：文件直接加入，目录递归遍历
// （不跟随目录内符号链接），按绝对路径去重并排除 exclude。
func collectFiles(inputs []string, exclude string) ([]collectedFile, error) {
	seen := make(map[string]bool)
	var out []collectedFile
	excludeKey := ""
	if exclude != "" {
		excludeKey = pathKey(exclude)
	}
	add := func(p string, size int64, sizeKnown bool) {
		abs, err := filepath.Abs(p)
		if err != nil {
			return
		}
		key := pathKey(abs)
		if key == excludeKey || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, collectedFile{path: abs, size: size, sizeKnown: sizeKnown})
	}

	for _, input := range inputs {
		info, err := os.Stat(input)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", input, err)
		}
		if !info.IsDir() {
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("%s: 不是普通文件或目录", input)
			}
			add(canonicalFile(input), info.Size(), true)
			continue
		}
		// 目录输入先解析真实路径（输入目录本身可能是符号链接或 8.3 短名），
		// WalkDir 产出的路径因此与 baseDir 同为真实路径，无需逐文件解析。
		root := input
		if resolved, rerr := filepath.EvalSymlinks(input); rerr == nil {
			root = resolved
		}
		if absRoot, aerr := filepath.Abs(root); aerr == nil {
			root = absRoot
		}
		err = filepath.WalkDir(root, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.IsDir() {
				return nil
			}
			// 目录遍历不跟随符号链接/重解析点，避免跑到目录树之外或循环。
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			// Windows 上 DirEntry.Info 直接来自目录枚举缓冲区，不产生额外 syscall；
			// 其他平台交给 worker 回退到并行 os.Stat。
			if size, ok := dirEntrySize(d); ok {
				add(p, size, true)
			} else {
				add(p, 0, false)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("遍历目录 %s 失败: %w", input, err)
		}
	}
	return out, nil
}

// CollectFiles 展开输入列表：文件直接加入，目录递归遍历（不跟随目录内符号链接），
// 按绝对路径去重并排除 exclude（通常是即将写入的校验文件自身）。
func CollectFiles(inputs []string, exclude string) ([]string, error) {
	entries, err := collectFiles(inputs, exclude)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.path
	}
	return out, nil
}

func pathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}

// evalPath 返回路径的真实形式（解开符号链接与 Windows 8.3 短名）；
// 路径尚不存在或解析失败时退回 Clean 后的字面路径。
func evalPath(p string) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	return filepath.Clean(p)
}

// canonicalFile 返回文件的规范化绝对路径：只把父目录解析为真实路径，保留最后一段文件名。
// 这样文件输入（可能是符号链接或短名目录下的文件）与目录遍历结果、baseDir 处于
// 同一路径表示，既能正确去重，也能算出真正的相对路径。
func canonicalFile(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	dir := filepath.Dir(abs)
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	return filepath.Join(dir, filepath.Base(abs))
}

func resolveWorkers(requested, tasks int) int {
	if tasks < 1 {
		return 1
	}
	w := requested
	if w <= 0 {
		w = runtime.GOMAXPROCS(0)
		if w > 8 {
			w = 8
		}
	}
	if w < 1 {
		w = 1
	}
	if w > tasks {
		w = tasks
	}
	return w
}

// parallel 以固定 worker 数执行 tasks 个互不依赖的任务；fn 必须只写各自下标的槽位。
func parallel(tasks, workers int, fn func(i int)) {
	if tasks <= 0 {
		return
	}
	if workers <= 1 || tasks == 1 {
		for i := 0; i < tasks; i++ {
			fn(i)
		}
		return
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for i := range jobs {
				fn(i)
			}
		}()
	}
	for i := 0; i < tasks; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
}
