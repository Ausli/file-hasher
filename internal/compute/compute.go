// Package compute 提供「一次读盘、多算法并行」的文件哈希计算管线：
// 单读线程按 ChunkSize 分块读文件，把同一块广播给每个算法的工作线程；
// 读缓冲用固定数量的块循环复用（引用计数归还），整份文件只分配固定几块内存。
//
// 命令行版与 Windows GUI 共用这一份实现。
package compute

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Ausli/file-hasher/internal/hashing"
)

// Result 是单个算法的计算结果（Hex 为大写十六进制；Err 非 nil 时 Hex 无意义）。
type Result struct {
	Name string
	Hex  string
	Err  error
}

// BufferPool 复用 compute.File 的读缓冲，减少批量文件计算时的分配与 GC。
// 用 NewBufferPool 创建，可在多个并发 File 调用间共享（并发安全）；
// 大小按 2 的幂分档复用，返回的缓冲不清零。nil 表示不复用（每次新分配）。
type BufferPool struct {
	mu   sync.Mutex
	free map[int][][]byte
}

// NewBufferPool 创建读缓冲池。
func NewBufferPool() *BufferPool {
	return &BufferPool{free: make(map[int][][]byte)}
}

const minBufferClass = 4 << 10

// bufferClass 把请求大小向上取整到 2 的幂（最小 4 KiB），让相近大小的文件共用一档。
func bufferClass(size int) int {
	if size <= minBufferClass {
		return minBufferClass
	}
	return 1 << bits.Len(uint(size-1))
}

func (p *BufferPool) get(size int) []byte {
	if p == nil {
		return make([]byte, size)
	}
	class := bufferClass(size)
	p.mu.Lock()
	list := p.free[class]
	if len(list) == 0 {
		p.mu.Unlock()
		return make([]byte, size, class)
	}
	buf := list[len(list)-1]
	p.free[class] = list[:len(list)-1]
	p.mu.Unlock()
	return buf[:size]
}

func (p *BufferPool) put(buf []byte) {
	if p == nil || cap(buf) == 0 {
		return
	}
	full := buf[:cap(buf)]
	class := cap(full)
	p.mu.Lock()
	p.free[class] = append(p.free[class], full)
	p.mu.Unlock()
}

// Options 是 File 的参数。
type Options struct {
	Path       string
	FileSize   int64 // 已知文件大小时传入（用于裁剪读缓冲）；未知传 -1
	Algorithms []string
	ChunkSize  int // 读缓冲块大小（字节），必须 > 0
	// NewState 创建算法状态；nil 时使用 hashing.NewState（AVX2 汇编 + Go 标准库）。
	NewState func(name string) (hashing.State, error)
	// Progress 可选：累计已读字节数回调，每读到一个分块在读线程同步调用一次。
	Progress func(done int64)
	// Buffers 可选：复用读缓冲；nil 时每次调用新分配。
	Buffers *BufferPool
	// InlineLimit > 0 且文件大小已知、不超过该值且不超过一个分块时，
	// 在调用方 goroutine 内同步读入并串行计算全部算法，避免每文件创建 goroutine/通道。
	InlineLimit int
}

type worker struct {
	name  string
	ch    chan *chunkBuf
	done  chan struct{}
	state hashing.State
	res   Result
}

// chunkBuf 是读线程与工作线程之间传递的一块数据。
// 同一块会发给所有工作线程，最后一个用完的工作线程（refs 减到 0）把它还给缓冲池，
// 这样整份文件只分配固定几块内存，不再每块都 make 一个新的缓冲。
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

// File 计算 Path 的各算法哈希：单读线程 + 每算法一个工作线程。
// 读线程每读满一块就把同一份数据发给所有工作线程，再读下一块；
// 工作线程各自消费通道（容量 2，读线程最多领先约 2 块，内存有界）。
// FileSize < 0 表示大小未知（退回默认 4 块 × ChunkSize）；
// 已知大小时按需缩小缓冲块大小与块数，小文件不再白分配/清零数倍于文件的缓冲。
// 读缓冲循环复用（refs 引用计数，归零回池），不再每块重复分配与清零。
func File(opts Options) ([]Result, error) {
	if opts.ChunkSize <= 0 {
		return nil, fmt.Errorf("无效的缓冲大小: %d", opts.ChunkSize)
	}
	newState := opts.NewState
	if newState == nil {
		newState = hashing.NewState
	}
	f, err := os.Open(opts.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	if len(opts.Algorithms) == 0 {
		return []Result{}, nil
	}

	// 先把所有算法的状态都创建好，再启动工作线程：
	// 任一算法创建失败时直接返回，不会留下阻塞在通道上的 goroutine。
	states := make([]hashing.State, 0, len(opts.Algorithms))
	for _, name := range opts.Algorithms {
		st, err := newState(name)
		if err != nil {
			for _, s := range states {
				s.Close()
			}
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		states = append(states, st)
	}

	// 小文件同步快路径：避免每文件创建 goroutine/通道与额外 EOF 读取的调度开销。
	if opts.InlineLimit > 0 && opts.FileSize >= 0 && opts.FileSize <= int64(opts.InlineLimit) && opts.FileSize <= int64(opts.ChunkSize) {
		return fileInline(f, opts, states)
	}

	// 读缓冲池：默认 4 块（通道容量 2 + 正在处理 1 + 正在读 1，读线程不会因为缺缓冲而空等）；
	// 已知 FileSize 时按需裁剪块大小与块数。
	bufSize, bufCount := readBufferPlan(opts.FileSize, opts.ChunkSize)
	freeBufs := make(chan *chunkBuf, bufCount)
	for i := 0; i < bufCount; i++ {
		freeBufs <- &chunkBuf{buf: opts.Buffers.get(bufSize)}
	}

	workers := make([]*worker, 0, len(opts.Algorithms))
	for i, name := range opts.Algorithms {
		w := &worker{
			name:  name,
			ch:    make(chan *chunkBuf, 2),
			done:  make(chan struct{}),
			state: states[i],
			res:   Result{Name: name},
		}
		workers = append(workers, w)
		go func(w *worker) {
			defer close(w.done)
			defer w.state.Close()
			for chunk := range w.ch {
				if w.res.Err == nil {
					if werr := w.state.Write(chunk.data); werr != nil {
						w.res.Err = werr
					}
				}
				// 出错也要归还缓冲，否则读线程会卡在缓冲池上
				if chunk.refs.Add(-1) == 0 {
					freeBufs <- chunk
				}
			}
			if w.res.Err == nil {
				sum := w.state.Sum()
				if len(sum) == 0 {
					w.res.Err = errors.New("计算失败")
				} else {
					w.res.Hex = strings.ToUpper(hex.EncodeToString(sum))
				}
			}
		}(w)
	}

	// 单读线程：从池里取空闲缓冲读盘，发出去后由工作线程用完归还，不再每块新分配。
	var readErr error
	var done int64
	for {
		cb := <-freeBufs
		n, err := io.ReadFull(f, cb.buf)
		if n > 0 {
			cb.data = cb.buf[:n]
			cb.refs.Store(int32(len(workers)))
			if opts.Progress != nil {
				done += int64(n)
				opts.Progress(done)
			}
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

	results := make([]Result, 0, len(workers))
	for _, w := range workers {
		<-w.done
		results = append(results, w.res)
	}
	if opts.Buffers != nil {
		for i := 0; i < bufCount; i++ {
			cb := <-freeBufs
			opts.Buffers.put(cb.buf)
		}
	}
	return results, readErr
}

// fileInline 在调用方 goroutine 内同步读入已确定大小的单个小文件，并串行计算全部算法。
// 调用时 opts.FileSize 已保证落在 [0, min(InlineLimit, ChunkSize)]；states 归本函数负责关闭。
func fileInline(f *os.File, opts Options, states []hashing.State) ([]Result, error) {
	defer func() {
		for _, st := range states {
			st.Close()
		}
	}()
	size := int(opts.FileSize)
	bufSize := size
	if bufSize < 1 {
		bufSize = 1
	}
	buf := opts.Buffers.get(bufSize)
	defer opts.Buffers.put(buf)

	n, err := io.ReadFull(f, buf[:size])
	var readErr error
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		readErr = err
	}
	if n > 0 && opts.Progress != nil {
		opts.Progress(int64(n))
	}
	results := make([]Result, 0, len(opts.Algorithms))
	for i, name := range opts.Algorithms {
		r := Result{Name: name}
		if werr := states[i].Write(buf[:n]); werr != nil {
			r.Err = werr
		} else {
			sum := states[i].Sum()
			if len(sum) == 0 {
				r.Err = errors.New("计算失败")
			} else {
				r.Hex = strings.ToUpper(hex.EncodeToString(sum))
			}
		}
		results = append(results, r)
	}
	return results, readErr
}
