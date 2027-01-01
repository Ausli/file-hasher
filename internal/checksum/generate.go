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
	baseDir := cwd
	exclude := ""
	if opts.OutputPath != "" {
		absOut, err := filepath.Abs(opts.OutputPath)
		if err != nil {
			return GenerateResult{}, err
		}
		baseDir = filepath.Dir(absOut)
		exclude = absOut
	}

	files, err := CollectFiles(opts.Inputs, exclude)
	if err != nil {
		return GenerateResult{}, err
	}
	if len(files) == 0 {
		return GenerateResult{}, errors.New("未找到可计算的文件（输入为空目录，或只有被排除的输出文件）")
	}

	recorded := make([]string, len(files))
	for i, abs := range files {
		rel, rerr := filepath.Rel(baseDir, abs)
		if rerr != nil {
			rel = abs
		}
		recorded[i] = filepath.ToSlash(rel)
	}

	results := make([][]compute.Result, len(files))
	errs := make([]error, len(files))
	sizes := make([]int64, len(files))
	parallel(len(files), resolveWorkers(opts.Jobs, len(files)), func(i int) {
		info, err := os.Stat(files[i])
		if err != nil {
			errs[i] = err
			return
		}
		if !info.Mode().IsRegular() {
			errs[i] = errors.New("不是普通文件")
			return
		}
		sizes[i] = info.Size()
		res, err := compute.File(compute.Options{
			Path:       files[i],
			FileSize:   info.Size(),
			Algorithms: algs,
			ChunkSize:  chunk,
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
	for i := range files {
		if errs[i] != nil {
			out.Failures = append(out.Failures, Failure{Path: files[i], Err: errs[i]})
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
				out.Failures = append(out.Failures, Failure{Path: files[i], Err: fmt.Errorf("未得到算法 %s 的摘要", algo)})
				failed = true
				break
			}
			line, err := FormatLine(algo, hex, recorded[i])
			if err != nil {
				out.Failures = append(out.Failures, Failure{Path: files[i], Err: err})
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
			AbsPath: files[i],
			Hashes:  hashes,
		})
	}
	return out, nil
}

// CollectFiles 展开输入列表：文件直接加入，目录递归遍历（不跟随目录内符号链接），
// 按绝对路径去重并排除 exclude（通常是即将写入的校验文件自身）。
func CollectFiles(inputs []string, exclude string) ([]string, error) {
	seen := make(map[string]bool)
	var out []string
	excludeKey := ""
	if exclude != "" {
		excludeKey = pathKey(exclude)
	}
	add := func(p string) {
		abs, err := filepath.Abs(p)
		if err != nil {
			return
		}
		key := pathKey(abs)
		if key == excludeKey || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, abs)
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
			add(input)
			continue
		}
		root := input
		if resolved, rerr := filepath.EvalSymlinks(input); rerr == nil {
			root = resolved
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
			add(p)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("遍历目录 %s 失败: %w", input, err)
		}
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
