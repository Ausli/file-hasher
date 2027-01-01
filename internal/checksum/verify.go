package checksum

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Ausli/file-hasher/internal/compute"
	"github.com/Ausli/file-hasher/internal/hashing"
)

// VerifyStatus 是单条校验项的核对结果。
type VerifyStatus int

const (
	StatusOK VerifyStatus = iota
	StatusMismatch
	StatusMissing
	StatusReadError
)

// VerifyItem 是单条校验项的核对结果。
type VerifyItem struct {
	Entry        Entry
	ResolvedPath string
	Status       VerifyStatus
	ActualHex    string
	Err          error
}

// VerifyResult 是一次校验的完整结果（Items 顺序与清单中的条目顺序一致）。
type VerifyResult struct {
	Items   []VerifyItem
	Invalid []ParseIssue
}

// VerifyCounts 是核对结果计数。
type VerifyCounts struct {
	OK        int
	Mismatch  int
	Missing   int
	ReadError int
	Invalid   int
}

// Counts 汇总各类结果数量。
func (r VerifyResult) Counts() VerifyCounts {
	c := VerifyCounts{Invalid: len(r.Invalid)}
	for _, item := range r.Items {
		switch item.Status {
		case StatusOK:
			c.OK++
		case StatusMismatch:
			c.Mismatch++
		case StatusMissing:
			c.Missing++
		case StatusReadError:
			c.ReadError++
		}
	}
	return c
}

// VerifyOptions 是 Verify 的参数。
type VerifyOptions struct {
	ChecksumFile string
	// FallbackAlgorithm 用于清单里没有算法前缀的 GNU 格式行（如 sha256sum 输出）；
	// 为空时按摘要长度推断（优先 SHA-2），非空时必须与每行摘要长度匹配。
	FallbackAlgorithm string
	ChunkBytes        int
	Jobs              int
}

// Verify 解析校验文件并对其中每个条目逐文件核对。
// 清单中的相对路径相对于校验文件所在目录解析；同一文件的多条校验项会合并算法一次读取计算。
func Verify(opts VerifyOptions) (VerifyResult, error) {
	if opts.ChecksumFile == "" {
		return VerifyResult{}, errors.New("缺少校验文件路径")
	}
	fallback := ""
	if opts.FallbackAlgorithm != "" {
		algo, ok := hashing.NormalizeName(opts.FallbackAlgorithm)
		if !ok {
			return VerifyResult{}, fmt.Errorf("不支持的算法: %s", opts.FallbackAlgorithm)
		}
		if hashing.HexLength(algo) == 0 {
			return VerifyResult{}, fmt.Errorf("不支持的算法: %s", opts.FallbackAlgorithm)
		}
		fallback = algo
	}
	chunk := opts.ChunkBytes
	if chunk <= 0 {
		chunk = defaultChunkBytes
	}

	absSum, err := filepath.Abs(opts.ChecksumFile)
	if err != nil {
		return VerifyResult{}, err
	}
	parsed, err := ParseFile(absSum, fallback)
	if err != nil {
		return VerifyResult{}, fmt.Errorf("读取校验文件失败: %w", err)
	}
	out := VerifyResult{Invalid: parsed.Invalid}
	if len(parsed.Entries) == 0 {
		if len(parsed.Invalid) == 0 {
			return VerifyResult{}, errors.New("校验文件中没有可校验的条目")
		}
		return out, nil
	}

	baseDir := filepath.Dir(absSum)

	type fileGroup struct {
		path       string
		algorithms []string
	}
	var groups []*fileGroup
	groupIndex := make(map[string]int)
	itemGroup := make([]int, len(parsed.Entries))
	for i, e := range parsed.Entries {
		resolved := resolveEntryPath(baseDir, e.Path)
		key := pathKey(resolved)
		gi, ok := groupIndex[key]
		if !ok {
			gi = len(groups)
			groupIndex[key] = gi
			groups = append(groups, &fileGroup{path: resolved})
		}
		g := groups[gi]
		if !slices.Contains(g.algorithms, e.Algorithm) {
			g.algorithms = append(g.algorithms, e.Algorithm)
		}
		itemGroup[i] = gi
	}

	type outcome struct {
		missing   bool
		readErr   error
		hexByAlgo map[string]string
		errByAlgo map[string]error
	}
	outcomes := make([]outcome, len(groups))
	pool := compute.NewBufferPool()
	parallel(len(groups), resolveWorkers(opts.Jobs, len(groups)), func(gi int) {
		g := groups[gi]
		o := outcome{
			hexByAlgo: make(map[string]string, len(g.algorithms)),
			errByAlgo: make(map[string]error),
		}
		info, err := os.Stat(g.path)
		if err != nil {
			if os.IsNotExist(err) {
				o.missing = true
			} else {
				o.readErr = err
			}
			outcomes[gi] = o
			return
		}
		if info.IsDir() {
			o.readErr = errors.New("路径是目录")
			outcomes[gi] = o
			return
		}
		results, rerr := compute.File(compute.Options{
			Path:        g.path,
			FileSize:    info.Size(),
			Algorithms:  g.algorithms,
			ChunkSize:   chunk,
			Buffers:     pool,
			InlineLimit: inlineSmallFileLimit,
		})
		if rerr != nil {
			o.readErr = rerr
			outcomes[gi] = o
			return
		}
		for _, r := range results {
			if r.Err != nil {
				o.errByAlgo[r.Name] = r.Err
				continue
			}
			o.hexByAlgo[r.Name] = r.Hex
		}
		outcomes[gi] = o
	})

	out.Items = make([]VerifyItem, len(parsed.Entries))
	for i, e := range parsed.Entries {
		gi := itemGroup[i]
		o := outcomes[gi]
		item := VerifyItem{Entry: e, ResolvedPath: groups[gi].path}
		switch {
		case o.missing:
			item.Status = StatusMissing
		case o.readErr != nil:
			item.Status = StatusReadError
			item.Err = o.readErr
		case o.errByAlgo[e.Algorithm] != nil:
			item.Status = StatusReadError
			item.Err = o.errByAlgo[e.Algorithm]
		default:
			actual := o.hexByAlgo[e.Algorithm]
			if actual == "" {
				item.Status = StatusReadError
				item.Err = errors.New("未得到该算法的摘要")
			} else if strings.EqualFold(actual, e.Hex) {
				item.Status = StatusOK
				item.ActualHex = strings.ToUpper(actual)
			} else {
				item.Status = StatusMismatch
				item.ActualHex = strings.ToUpper(actual)
			}
		}
		out.Items[i] = item
	}
	return out, nil
}

// resolveEntryPath 把清单中的路径解析为绝对路径：相对路径相对于清单所在目录。
func resolveEntryPath(baseDir, name string) string {
	p := filepath.FromSlash(name)
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(baseDir, p))
}
