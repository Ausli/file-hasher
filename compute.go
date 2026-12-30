package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"

	"github.com/Ausli/file-hasher/internal/hashing"
)

// hashState 是计算管线使用的哈希状态接口（等价于 hashing.State，取别名便于测试替换）。
type hashState = hashing.State

// newStateFactory 返回创建哈希状态的工厂：默认走 hashing.NewState（翻译版 AVX2 汇编 +
// Go 标准库）；HASH_DEBUG=1 时在 stderr 打印当前 CPU 实际可用的引擎。
func newStateFactory() func(string) (hashState, error) {
	if strings.TrimSpace(os.Getenv("HASH_DEBUG")) != "" {
		if hashing.NativeAvailable() {
			fmt.Fprintf(os.Stderr, "[engine] Go 标准库 + AVX2 %s 汇编\n", strings.Join(hashing.NativeAlgorithms(), "/"))
		} else {
			fmt.Fprintln(os.Stderr, "[engine] Go 标准库")
		}
	}
	return hashing.NewState
}

// ---------------------------------------------------------------- 核心计算

type algResult struct {
	name string
	hex  string
	err  error
}

type worker struct {
	name  string
	ch    chan *chunkBuf
	done  chan struct{}
	state hashState
	res   algResult
}

// chunkBuf 是读线程与工作线程之间传递的一块数据。
// 同一块会发给所有工作线程，最后一个用完的工作线程（refs 减到 0）把它还给缓冲池，
// 这样整份文件只分配固定几块内存，不再每块都 make 一个新的 4 MB 缓冲。
type chunkBuf struct {
	buf  []byte // 固定容量，供 io.ReadFull 读满
	data []byte // 本次实际读到的数据（buf[:n]）
	refs atomic.Int32
}

const defaultReadBufCount = 4

// readBufferPlan 返回读缓冲池的块大小与块数：
//   - fileSize < 0 表示文件大小未知，退回默认 chunkSize × 4 块；
//   - 文件不足一块时块大小缩为 max(fileSize, 1) 且只用 1 块；
//   - 文件不足 4 块时块数按总块数减少（1..4），避免白分配/清零 16 MB。
func readBufferPlan(fileSize int64, chunkSize int) (bufSize, bufCount int) {
	bufSize = chunkSize
	bufCount = defaultReadBufCount
	if fileSize < 0 {
		return
	}
	if fileSize < int64(bufSize) {
		bufSize = int(fileSize)
		if bufSize < 1 {
			bufSize = 1
		}
	}
	chunks := (fileSize + int64(bufSize) - 1) / int64(bufSize)
	if chunks < 1 {
		chunks = 1
	}
	if chunks < int64(bufCount) {
		bufCount = int(chunks)
	}
	return
}

// computeHashes 单读线程 + 每算法一个工作线程：
// 读线程每读满一块就把同一份数据发给所有工作线程，再读下一块；
// 工作线程各自消费通道（容量 2，读线程最多领先约 2 块，内存有界）。
// fileSize < 0 表示大小未知（退回默认 4 块 × chunkSize）；
// 已知大小时按需缩小缓冲块大小与块数，小文件不再白分配/清零数倍于文件的缓冲。
// 读缓冲循环复用（refs 引用计数，归零回池），不再每块重复分配与清零。
func computeHashes(path string, fileSize int64, names []string, chunkSize int, newState func(string) (hashState, error)) ([]algResult, error) {
	if chunkSize <= 0 {
		return nil, fmt.Errorf("无效的缓冲大小: %d", chunkSize)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	if len(names) == 0 {
		return []algResult{}, nil
	}

	// 先把所有算法的状态都创建好，再启动工作线程：
	// 任一算法创建失败时直接返回，不会留下阻塞在通道上的 goroutine。
	states := make([]hashState, 0, len(names))
	for _, name := range names {
		st, err := newState(name)
		if err != nil {
			for _, s := range states {
				s.Close()
			}
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		states = append(states, st)
	}

	// 读缓冲池：默认 4 块（通道容量 2 + 正在处理 1 + 正在读 1，读线程不会因为缺缓冲而空等）；
	// 已知 fileSize 时按需裁剪块大小与块数。
	bufSize, bufCount := readBufferPlan(fileSize, chunkSize)
	freeBufs := make(chan *chunkBuf, bufCount)
	for i := 0; i < bufCount; i++ {
		freeBufs <- &chunkBuf{buf: make([]byte, bufSize)}
	}

	workers := make([]*worker, 0, len(names))
	for i, name := range names {
		w := &worker{
			name:  name,
			ch:    make(chan *chunkBuf, 2),
			done:  make(chan struct{}),
			state: states[i],
			res:   algResult{name: name},
		}
		workers = append(workers, w)
		go func(w *worker) {
			defer close(w.done)
			defer w.state.Close()
			for chunk := range w.ch {
				if w.res.err == nil {
					if werr := w.state.Write(chunk.data); werr != nil {
						w.res.err = werr
					}
				}
				// 出错也要归还缓冲，否则读线程会卡在缓冲池上
				if chunk.refs.Add(-1) == 0 {
					freeBufs <- chunk
				}
			}
			if w.res.err == nil {
				sum := w.state.Sum()
				if len(sum) == 0 {
					w.res.err = errors.New("计算失败")
				} else {
					w.res.hex = strings.ToUpper(hex.EncodeToString(sum))
				}
			}
		}(w)
	}

	// 单读线程：从池里取空闲缓冲读盘，发出去后由工作线程用完归还，不再每块新分配。
	var readErr error
	for {
		cb := <-freeBufs
		n, err := io.ReadFull(f, cb.buf)
		if n > 0 {
			cb.data = cb.buf[:n]
			cb.refs.Store(int32(len(workers)))
			for _, w := range workers {
				w.ch <- cb
			}
		} else {
			freeBufs <- cb // 没读到数据，缓冲直接还回去
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
				readErr = err
			}
			break
		}
	}
	for _, w := range workers {
		close(w.ch)
	}

	results := make([]algResult, 0, len(workers))
	for _, w := range workers {
		<-w.done
		results = append(results, w.res)
	}
	return results, readErr
}
