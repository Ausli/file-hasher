//go:build amd64 && !purego && (windows || linux || darwin)

package hashing

// 汇编层对抗性安全测试（针对翻译自 OpenSSL 的 sha256_openssl_avx2_amd64.s /
// sha512_openssl_avx2_amd64.s）：
//
//  1. 静态审计：指令白名单、栈帧偏移边界（按偏移 + 访问宽度检查）、只读常量表、
//     无 CALL / 间接跳转 / 写 SP / 写 FP / 写全局、内存基址白名单、窗口指针只能按白名单方式修改、
//     RET 前有 VZEROUPPER；并用变异测试确认审计本身不是空转。
//     审计边界：窗口指针（SI/R12/R13）与 K 表指针（BP）的动态取值范围不做静态推导，
//     由循环逻辑与保护页 / 栈帧哨兵 / 差分等运行测试覆盖；
//  2. 保护页：数据尾部剩余字节落在保护页内（非块整数倍长度）时不得触碰；
//     输入指针落在保护页起点且长度不足一块时不得解引用；state 贴保护页且非对齐；
//  3. 调用方栈帧哨兵；深递归强制触发栈增长（SHA512 压缩函数非 NOSPLIT）后调用；
//  4. 异步抢占 + GC 压力下并发调用汇编压缩函数，验证不破坏 g 寄存器 / 栈帧 / 状态；
//  5. 调用路径零堆分配、输入缓冲不被改写；
//  6. 随机差分：随机长度 / 对齐 / 切分与 Go 标准库对拍。

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unsafe"
)

// ---------------------------------------------------------------- 静态审计

type asmAuditSpec struct {
	file       string
	symbol     string         // TEXT 符号（不含 ·）
	frameSize  int            // $N-M 中的 N
	argSize    int            // $N-M 中的 M
	nosplit    bool           // TEXT 是否要求 NOSPLIT
	globals    map[string]int // 允许的 GLOBL 名字 → 字节数（必须全部 RODATA|NOPTR）
	mnemonics  map[string]bool
	baseRanges map[string][2]int // 内存操作数基址 → 允许的访问区间 [lo, hi)（偏移 + 访问宽度；LEAQ 只查偏移）
	siWrites   map[string]bool   // 允许修改 SI 的指令（助记符 + 操作数，去掉目标寄存器）
	bpWrites   map[string]bool   // 允许修改 BP 的指令
	allowLEAQ  map[string]bool   // 允许出现在汇编里的 LEAQ 完整指令（除纯算术三操作数 LEAQ 外）
}

func setOf(xs ...string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

func sha256AuditSpec() asmAuditSpec {
	return asmAuditSpec{
		file:      "sha256_openssl_avx2_amd64.s",
		symbol:    "·sha256BlockAVX2",
		frameSize: 640,
		argSize:   32,
		nosplit:   false, // 与 sha512 一致：不占 nosplit 栈预算，由 Go 插入栈增长检查
		globals:   map[string]int{"·sha256OsslK256": 608},
		mnemonics: setOf(
			"ADDL", "ADDQ", "ANDL", "ANDNL", "ANDQ", "CMOVQEQ", "CMPB", "CMPQ",
			"JAE", "JBE", "JE", "JMP", "JNE", "JZ",
			"LEAL", "LEAQ", "MOVL", "MOVQ", "PCALIGN", "RET", "RORXL", "SUBQ", "XORL",
			"VINSERTI128", "VMOVDQU", "VPADDD", "VPALIGNR", "VPSHUFB", "VPSHUFD",
			"VPSLLD", "VPSRLD", "VPSRLQ", "VPXOR", "VZEROUPPER",
		),
		baseRanges: map[string][2]int{
			"SP":  {0, 640},   // 栈槽 0..47 与窗口 [64,624) 都在 640 内
			"DI":  {0, 32},    // state *[8]uint32
			"SI":  {-128, 64}, // 输入块指针 -64..-16、偏置前初始存 W+K（32+32=64）、偏置后窗口最小 -128
			"BP":  {0, 128},   // K256 表指针（最大 96(BP)+32 = 128；表长 608 由循环条件约束）
			"R12": {0, 64},    // 第二块输入指针（最多 4 × 16 字节）
		},
		siWrites: setOf(
			"MOVQ data_base+8(FP)", "LEAQ 64(SI)", "MOVQ 40(SP)",
			"LEAQ -64(SI)", "MOVQ 24(SP)", "LEAQ 128(SI)",
		),
		bpWrites: setOf(
			"LEAQ ·sha256OsslK256(SB)", "ADDQ $128", "LEAQ 128(BP)",
			"MOVQ 40(SP)", "LEAQ -64(BP)",
		),
		allowLEAQ: setOf(
			"LEAQ 512(SP), R10", "LEAQ -448(R10), R11",
			"LEAQ ·sha256OsslK256(SB), BP", "LEAQ 64(SI), SI", "LEAQ -64(SI), SI", "LEAQ 128(BP), BP",
			"LEAQ -64(BP), BP", "LEAQ 128(SI), SI",
		),
	}
}

func sha512AuditSpec() asmAuditSpec {
	return asmAuditSpec{
		file:      "sha512_openssl_avx2_amd64.s",
		symbol:    "·sha512BlockAVX2",
		frameSize: 1408,
		argSize:   32,
		nosplit:   false, // 栈帧超过 nosplit 上限，由 Go 插入栈增长检查
		globals:   map[string]int{"·sha512OsslK512": 1312},
		mnemonics: setOf(
			"ADDQ", "ANDNQ", "ANDQ", "CMOVQEQ", "CMPB", "CMPQ",
			"JAE", "JBE", "JE", "JMP", "JNE", "JZ",
			"LEAQ", "MOVQ", "PCALIGN", "RET", "RORXQ", "SUBQ", "XORQ",
			"VINSERTI128", "VMOVDQU", "VPADDQ", "VPALIGNR", "VPSHUFB",
			"VPSLLQ", "VPSRLQ", "VPXOR", "VZEROUPPER",
		),
		baseRanges: map[string][2]int{
			"SP":  {0, 1408},    // 栈槽 0..47 与窗口 [64,1408) 都在 1408 内
			"DI":  {0, 64},      // state *[8]uint64
			"SI":  {-256, 112},  // 输入块指针 -128..-16、偏置后窗口指针（最小 -256，最大 104+8 = 112）
			"R13": {-128, 128},  // 虚拟窗口基址 S（最大 96(R13)+32 = 128）
			"BP":  {-128, 1184}, // K512 表指针（最大 1152(BP)+32 = 1184；表长 1312 由循环条件约束）
			"R12": {0, 128},     // 第二块输入指针（最多 8 × 16 字节）
		},
		siWrites: setOf(
			"MOVQ data_base+8(FP)", "LEAQ 128(SI)", "LEAQ 128(R13)",
			"LEAQ -128(SI)", "MOVQ 24(SP)", "LEAQ 256(SI)",
		),
		bpWrites: setOf(
			"LEAQ ·sha512OsslK512+128(SB)", "ADDQ $256", "LEAQ 256(BP)",
			"LEAQ 896(SI)", "LEAQ -128(BP)",
		),
		// sha512 的 LEAQ 除了白名单里的窗口 / K 表地址计算外，大量用于三操作数加法
		// （LEAQ 0(base)(index*1), dst），单独在审计里识别。
		allowLEAQ: setOf(
			"LEAQ 1216(SP), R10", "LEAQ -1152(R10), R11", "LEAQ ·sha512OsslK512+128(SB), BP",
			"LEAQ 128(SI), SI", "LEAQ 128(R13), SI", "LEAQ -128(SI), SI", "LEAQ 256(BP), BP",
			"LEAQ 896(SI), BP", "LEAQ -128(BP), BP", "LEAQ 256(SI), SI",
		),
	}
}

var (
	reAsmText   = regexp.MustCompile(`^TEXT\s+(\S+)\(SB\),\s*(?:([^,]+),\s*)?\$(\d+)-(\d+)$`)
	reAsmGlobl  = regexp.MustCompile(`^GLOBL\s+(\S+)\(SB\),\s*([A-Z|]+),\s*\$(\d+)$`)
	reAsmData   = regexp.MustCompile(`^DATA\s+(\S+?)(?:\+(\d+))?\(SB\)/(\d+),\s*\$(\S+)$`)
	reAsmMem    = regexp.MustCompile(`^(?:(-?\d+))?\(([A-Z0-9]+)\)$`)
	reAsmSBRef  = regexp.MustCompile(`^(·[A-Za-z0-9_]+)(?:\+(\d+))?\(SB\)$`)
	reAsmLEA3op = regexp.MustCompile(`^LEAQ 0\([A-Z0-9]+\)\([A-Z0-9]+\*1\), [A-Z0-9]+$`)
	reAsmJcc    = regexp.MustCompile(`^J[A-Z]+$`)
)

// asmSourcePath 返回 .s 源文件路径：以测试源文件所在目录为准（不依赖运行时的 cwd，
// 直接运行 go test -c 编译出的测试二进制时也能找到），找不到再退回当前目录。
func asmSourcePath(name string) string {
	if _, thisFile, _, ok := runtime.Caller(0); ok {
		p := filepath.Join(filepath.Dir(thisFile), name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return name
}

// TestASMStaticSafetyAudit 静态审计两个翻译版压缩函数汇编文件的结构不变量。
// 任何新增指令 / 改动栈帧 / 改动内存写入目标都会让这个测试失败，迫使改动先经过人工复核。
func TestASMStaticSafetyAudit(t *testing.T) {
	for _, spec := range []asmAuditSpec{sha256AuditSpec(), sha512AuditSpec()} {
		spec := spec
		t.Run(spec.file, func(t *testing.T) {
			raw, err := os.ReadFile(asmSourcePath(spec.file))
			if err != nil {
				t.Fatalf("读取 %s 失败: %v", spec.file, err)
			}
			for _, p := range auditAsmSource(spec, string(raw)) {
				t.Error(p)
			}
		})
	}
}

// TestASMStaticAuditCatchesTampering 变异测试：确认静态审计能发现常见的危险改动，
// 防止审计规则在后续重构中被悄悄削弱成空转。
func TestASMStaticAuditCatchesTampering(t *testing.T) {
	raw, err := os.ReadFile(asmSourcePath("sha256_openssl_avx2_amd64.s"))
	if err != nil {
		t.Fatal(err)
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if probs := auditAsmSource(sha256AuditSpec(), src); len(probs) != 0 {
		t.Fatalf("原始汇编未通过审计: %s", probs[0])
	}
	mutations := []struct{ name, old, new string }{
		{"写全局只读区", "\tVZEROUPPER\n\tRET", "\tMOVQ R10, ·sha256OsslK256+0(SB)\n\tVZEROUPPER\n\tRET"},
		{"去掉 VZEROUPPER 收尾", "\tVZEROUPPER\n\tRET", "\tRET"},
		{"写 SP", "\tMOVQ DI, 0(SP)", "\tADDQ $64, SP"},
		{"栈帧越界", "\tMOVQ DI, 0(SP)", "\tMOVQ DI, 900(SP)"},
		{"栈帧内越界宽度", "\tMOVQ DI, 0(SP)", "\tMOVQ DI, 636(SP)"},
		{"改用对齐向量访存", "\tVMOVDQU ·sha256OsslK256+544(SB), Y8", "\tVMOVDQA ·sha256OsslK256+544(SB), Y8"},
		{"任意改动窗口指针", "\tLEAQ -64(SI), SI", "\tLEAQ -32(SI), SI"},
		{"新增未审计指令", "\tVZEROUPPER\n\tRET", "\tCPUID\n\tVZEROUPPER\n\tRET"},
		{"PCALIGN 非 32 字节对齐", "\tPCALIGN $32", "\tPCALIGN $16"},
	}
	for _, m := range mutations {
		if !strings.Contains(src, m.old) {
			t.Fatalf("变异 %q 的锚点不存在: %q", m.name, m.old)
		}
		mutated := strings.Replace(src, m.old, m.new, 1)
		if probs := auditAsmSource(sha256AuditSpec(), mutated); len(probs) == 0 {
			t.Errorf("变异 %q 未被静态审计发现", m.name)
		}
	}
}

func auditAsmSource(spec asmAuditSpec, src string) []string {
	var probs []string
	add := func(format string, args ...any) { probs = append(probs, fmt.Sprintf(format, args...)) }

	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")

	type insn struct {
		lineNo int
		mn     string
		ops    []string
		full   string // 助记符 + 操作数，逗号后单空格
	}

	var (
		insns     []insn
		labels    = map[string]bool{}
		texts     []string
		globals   = map[string]int{}
		dataLines []struct {
			lineNo     int
			name       string
			off, width int
			raw        string
		}
	)

	for i, rawLine := range lines {
		lineNo := i + 1
		line := rawLine
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasSuffix(line, ":") {
			labels[strings.TrimSuffix(line, ":")] = true
			continue
		}
		switch {
		case strings.HasPrefix(line, "TEXT "):
			texts = append(texts, line)
			continue
		case strings.HasPrefix(line, "GLOBL "):
			m := reAsmGlobl.FindStringSubmatch(line)
			if m == nil {
				add("第 %d 行 GLOBL 语法无法解析: %q", lineNo, line)
				continue
			}
			name, flags, size := m[1], m[2], m[3]
			if !strings.Contains(flags, "RODATA") || !strings.Contains(flags, "NOPTR") {
				add("第 %d 行 GLOBL %s 必须是 RODATA|NOPTR（禁止可写全局状态），实际 %q", lineNo, name, flags)
			}
			n, err := strconv.Atoi(size)
			if err != nil {
				add("第 %d 行 GLOBL 大小无法解析: %q", lineNo, line)
				continue
			}
			if _, ok := spec.globals[name]; !ok {
				add("第 %d 行出现未审计的 GLOBL %s", lineNo, name)
			}
			globals[name] = n
			continue
		case strings.HasPrefix(line, "DATA "):
			m := reAsmData.FindStringSubmatch(line)
			if m == nil {
				add("第 %d 行 DATA 语法无法解析: %q", lineNo, line)
				continue
			}
			off := 0
			if m[2] != "" {
				off, _ = strconv.Atoi(m[2])
			}
			width, _ := strconv.Atoi(m[3])
			dataLines = append(dataLines, struct {
				lineNo     int
				name       string
				off, width int
				raw        string
			}{lineNo, m[1], off, width, line})
			continue
		case line == "NO_LOCAL_POINTERS":
			continue
		}

		// 指令：助记符 + 逗号分隔的操作数
		sp := strings.IndexAny(line, " \t")
		var mn, rest string
		if sp < 0 {
			mn = line
		} else {
			mn = line[:sp]
			rest = strings.TrimSpace(line[sp+1:])
		}
		if !spec.mnemonics[mn] {
			add("第 %d 行出现白名单外指令 %q: %s", lineNo, mn, line)
			continue
		}
		var ops []string
		if rest != "" {
			for _, op := range strings.Split(rest, ",") {
				ops = append(ops, strings.TrimSpace(op))
			}
		}
		full := mn
		if rest != "" {
			full += " " + strings.Join(ops, ", ")
		}
		insns = append(insns, insn{lineNo: lineNo, mn: mn, ops: ops, full: full})
	}

	// TEXT：恰好一个函数、符号 / 栈帧 / 参数大小 / NOSPLIT 与预期一致
	if len(texts) != 1 {
		add("期望恰好 1 个 TEXT，实际 %d 个: %v", len(texts), texts)
		return probs
	}
	tm := reAsmText.FindStringSubmatch(texts[0])
	if tm == nil {
		add("TEXT 行无法解析: %q", texts[0])
		return probs
	}
	sym, flags, frameStr, argStr := tm[1], strings.TrimSpace(tm[2]), tm[3], tm[4]
	frame, _ := strconv.Atoi(frameStr)
	args, _ := strconv.Atoi(argStr)
	if sym != spec.symbol {
		add("TEXT 符号 = %s，期望 %s", sym, spec.symbol)
	}
	if frame != spec.frameSize {
		add("栈帧大小 = %d，期望 %d（改栈帧必须同步更新审计测试）", frame, spec.frameSize)
	}
	if args != spec.argSize {
		add("参数区大小 = %d，期望 %d", args, spec.argSize)
	}
	if strings.Contains(flags, "NOSPLIT") != spec.nosplit {
		add("TEXT NOSPLIT = %v，期望 %v", strings.Contains(flags, "NOSPLIT"), spec.nosplit)
	}

	// GLOBL 集合必须与预期完全一致（多一个符号 = 多一块可能被改写的内存）
	if len(globals) != len(spec.globals) {
		add("GLOBL 数量 = %d，期望 %d: %v", len(globals), len(spec.globals), globals)
	}
	for name, wantSize := range spec.globals {
		got, ok := globals[name]
		if !ok {
			add("缺少 GLOBL %s", name)
			continue
		}
		if got != wantSize {
			add("GLOBL %s 大小 = %d，期望 %d", name, got, wantSize)
		}
	}

	// DATA：符号已声明、偏移 + 宽度不越界
	for _, d := range dataLines {
		size, ok := globals[d.name]
		if !ok {
			add("第 %d 行 DATA 引用未声明的符号 %s", d.lineNo, d.name)
			continue
		}
		if d.off < 0 || d.off+d.width > size {
			add("第 %d 行 DATA %s+%d/%d 越过 GLOBL 大小 %d", d.lineNo, d.name, d.off, d.width, size)
		}
	}

	// memAccessWidth 估算指令中内存操作数的访问宽度（字节）。
	// 向量指令按涉及的向量寄存器宽度判定（Y 开头 32、X 开头 16；VINSERTI128 的内存源固定 16），
	// 标量指令按助记符后缀判定（CMPB=1、L 结尾=4、Q 结尾=8）。
	memAccessWidth := func(in insn) int {
		if strings.HasPrefix(in.mn, "V") {
			if in.mn == "VINSERTI128" {
				return 16
			}
			for _, op := range in.ops {
				if strings.HasPrefix(op, "Y") {
					return 32
				}
				if strings.HasPrefix(op, "X") {
					return 16
				}
			}
			return 0
		}
		switch {
		case in.mn == "CMPB":
			return 1
		case strings.HasSuffix(in.mn, "L"):
			return 4
		case strings.HasSuffix(in.mn, "Q"):
			return 8
		}
		return 0
	}

	// 逐指令检查
	retCount := 0
	for idx, in := range insns {
		// 跳转目标必须是本文件里的标签
		if reAsmJcc.MatchString(in.mn) {
			if len(in.ops) != 1 || !labels[in.ops[0]] {
				add("第 %d 行 %s 的跳转目标不是本文件标签: %q", in.lineNo, in.mn, in.full)
			}
			continue
		}
		if in.mn == "RET" {
			retCount++
			if idx == 0 || insns[idx-1].mn != "VZEROUPPER" {
				add("第 %d 行 RET 前一条指令不是 VZEROUPPER（会留下脏的 YMM 上半状态）", in.lineNo)
			}
			continue
		}

		// 目标操作数是最后一个操作数
		var dst string
		if len(in.ops) > 0 {
			dst = in.ops[len(in.ops)-1]
		}
		if dst == "SP" {
			add("第 %d 行试图写 SP: %s", in.lineNo, in.full)
		}
		if dst == "FP" || strings.Contains(dst, "(FP)") {
			add("第 %d 行试图写 FP 参数区: %s", in.lineNo, in.full)
		}
		if strings.Contains(dst, "(SB)") {
			add("第 %d 行试图写全局只读区: %s", in.lineNo, in.full)
		}

		// SI / BP 是虚拟窗口指针 / K 表指针：只允许按白名单方式修改
		if dst == "SI" {
			key := in.mn + " " + strings.Join(in.ops[:len(in.ops)-1], ", ")
			if !spec.siWrites[key] {
				add("第 %d 行修改 SI 的方式不在白名单: %s", in.lineNo, in.full)
			}
		}
		if dst == "BP" {
			key := in.mn + " " + strings.Join(in.ops[:len(in.ops)-1], ", ")
			if !spec.bpWrites[key] {
				add("第 %d 行修改 BP 的方式不在白名单: %s", in.lineNo, in.full)
			}
		}

		// LEAQ：除白名单里的地址计算外，只允许纯三操作数加法形式
		if in.mn == "LEAQ" {
			if !spec.allowLEAQ[in.full] && !reAsmLEA3op.MatchString(in.full) {
				add("第 %d 行 LEAQ 形式未审计: %s", in.lineNo, in.full)
			}
		}

		// PCALIGN 只用于 JCC Erratum 收尾：固定 32 字节对齐，防止换成其他对齐参数
		if in.mn == "PCALIGN" && in.full != "PCALIGN $32" {
			add("第 %d 行 PCALIGN 只允许 $32: %s", in.lineNo, in.full)
		}

		// 操作数检查：内存操作数 / FP / SB 引用
		for opIdx, op := range in.ops {
			isDst := opIdx == len(in.ops)-1
			if strings.Contains(op, "(FP)") {
				if isDst {
					add("第 %d 行写 FP: %s", in.lineNo, in.full)
				}
				off, ok := fpOffset(op)
				if !ok || off < 0 || off >= spec.argSize {
					add("第 %d 行 FP 偏移越界: %s", in.lineNo, in.full)
				}
				continue
			}
			if strings.Contains(op, "(SB)") {
				sm := reAsmSBRef.FindStringSubmatch(op)
				if sm == nil {
					add("第 %d 行 SB 引用无法解析: %s", in.lineNo, in.full)
					continue
				}
				name := sm[1]
				size, ok := globals[name]
				if !ok {
					add("第 %d 行引用未声明符号 %s: %s", in.lineNo, name, in.full)
					continue
				}
				off := 0
				if sm[2] != "" {
					off, _ = strconv.Atoi(sm[2])
				}
				if off < 0 || off >= size {
					add("第 %d 行 SB 偏移越界: %s", in.lineNo, in.full)
				}
				if isDst {
					add("第 %d 行写 SB 引用: %s", in.lineNo, in.full)
				}
				continue
			}
			m := reAsmMem.FindStringSubmatch(op)
			if m == nil {
				continue
			}
			base := m[2]
			// LEAQ 只算地址不访存：除 SP 基址（必须落在栈帧内）外不做访存基址限制
			if in.mn == "LEAQ" && base != "SP" {
				continue
			}
			rng, ok := spec.baseRanges[base]
			if !ok {
				add("第 %d 行出现白名单外内存基址 %s: %s", in.lineNo, base, in.full)
				continue
			}
			off := 0
			if m[1] != "" {
				off, _ = strconv.Atoi(m[1])
			}
			if in.mn == "LEAQ" {
				// LEAQ 只算地址不访存：只检查偏移落在范围内，不计访问宽度。
				if off < rng[0] || off >= rng[1] {
					add("第 %d 行 %s 偏移 %d 超出审计范围 [%d,%d): %s", in.lineNo, base, off, rng[0], rng[1], in.full)
				}
				continue
			}
			w := memAccessWidth(in)
			if w == 0 {
				add("第 %d 行 %s 无法推断内存访问宽度: %s", in.lineNo, base, in.full)
				continue
			}
			if off < rng[0] || off+w > rng[1] {
				add("第 %d 行 %s 访问区间 [%d,%d) 超出审计范围 [%d,%d): %s", in.lineNo, base, off, off+w, rng[0], rng[1], in.full)
			}
		}
	}
	if retCount != 1 {
		add("RET 数量 = %d，期望恰好 1 个", retCount)
	}

	// 每条标签都应被引用（防止死代码/隐藏路径）
	used := map[string]bool{}
	for _, in := range insns {
		if reAsmJcc.MatchString(in.mn) && len(in.ops) == 1 {
			used[in.ops[0]] = true
		}
	}
	var unused []string
	for lb := range labels {
		if !used[lb] {
			unused = append(unused, lb)
		}
	}
	sort.Strings(unused)
	if len(unused) > 0 {
		add("存在没有被任何跳转引用的标签（潜在隐藏路径）: %v", unused)
	}
	return probs
}

func fpOffset(op string) (int, bool) {
	// 形如 "state+0(FP)" / "data_base+8(FP)" / "data_len+16(FP)"
	i := strings.Index(op, "(")
	if i < 0 {
		return 0, false
	}
	head := op[:i]
	plus := strings.LastIndex(head, "+")
	if plus < 0 {
		return 0, false
	}
	n, err := strconv.Atoi(head[plus+1:])
	if err != nil {
		return 0, false
	}
	return n, true
}

// ---------------------------------------------------------------- 保护页：尾部剩余字节落在保护页

// TestASMGuardPagePartialTail 构造「完整块可读 + 剩余字节落在保护页内」的切片：
// 压缩函数只允许处理完整块，绝不能读取（或写入）保护页里的剩余字节。
func TestASMGuardPagePartialTail(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	page := newGuardPage(t)
	rand.New(rand.NewSource(301)).Read(page)
	ps := len(page)

	// SHA-256：64 字节块
	{
		iv := sha256IV
		refOf := func(data []byte) [8]uint32 {
			h := iv
			buf := append([]byte(nil), data...)
			sha256BlockAVX2(&h, buf)
			return h
		}
		for _, full := range []int{64, 128, 192, 320, 512} {
			for _, tail := range []int{1, 7, 31, 63} {
				if full+tail > ps {
					continue
				}
				start := ps - full
				// 前 full 字节在可读页内，后 tail 字节落入尾部保护页
				ext := unsafe.Slice(&page[start], full+tail)
				want := refOf(page[start:ps])
				h := iv
				sha256BlockAVX2(&h, ext)
				if h != want {
					t.Fatalf("sha256 full=%d tail=%d: got %x want %x", full, tail, h, want)
				}
			}
		}
		// 长度不足一块，指针本身落在保护页起点：不得解引用，state 不变
		guardStart := unsafe.Add(unsafe.Pointer(&page[ps-1]), 1)
		for _, n := range []int{1, 2, 63} {
			h := iv
			sha256BlockAVX2(&h, unsafe.Slice((*byte)(guardStart), n))
			if h != iv {
				t.Fatalf("sha256 len=%d at guard start: state modified %x", n, h)
			}
		}
	}

	// SHA-512：128 字节块
	{
		iv := sha512IV
		refOf := func(data []byte) [8]uint64 {
			h := iv
			buf := append([]byte(nil), data...)
			sha512BlockAVX2(&h, buf)
			return h
		}
		for _, full := range []int{128, 256, 384, 512} {
			for _, tail := range []int{1, 15, 63, 127} {
				if full+tail > ps {
					continue
				}
				start := ps - full
				ext := unsafe.Slice(&page[start], full+tail)
				want := refOf(page[start:ps])
				h := iv
				sha512BlockAVX2(&h, ext)
				if h != want {
					t.Fatalf("sha512 full=%d tail=%d: got %x want %x", full, tail, h, want)
				}
			}
		}
		guardStart := unsafe.Add(unsafe.Pointer(&page[ps-1]), 1)
		for _, n := range []int{1, 2, 127} {
			h := iv
			sha512BlockAVX2(&h, unsafe.Slice((*byte)(guardStart), n))
			if h != iv {
				t.Fatalf("sha512 len=%d at guard start: state modified %x", n, h)
			}
		}
	}
}

// ---------------------------------------------------------------- 保护页：state 非对齐 + 贴保护页

func TestASMGuardPageStateAlignment(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	dataPage := newGuardPage(t)
	statePage := newGuardPage(t)
	rand.New(rand.NewSource(302)).Read(dataPage)
	ps := len(dataPage)
	sp := len(statePage)

	// SHA-256：state 按 4 字节对齐，扫描页首/页尾贴保护页的所有对齐偏移
	{
		data := dataPage[ps-64*3:]
		ref := sha256IV
		buf := append([]byte(nil), data...)
		sha256BlockAVX2(&ref, buf)
		for _, off := range []int{0, 4, 8, 12, 16, 20, 24, 28, 32, 36, 40, 44, 48, 52, 56, 60, 64, 128} {
			st := (*[8]uint32)(unsafe.Pointer(&statePage[off]))
			*st = sha256IV
			sha256BlockAVX2(st, data)
			if *st != ref {
				t.Fatalf("sha256 state offset %d (head): mismatch", off)
			}
			st = (*[8]uint32)(unsafe.Pointer(&statePage[sp-32-off]))
			*st = sha256IV
			sha256BlockAVX2(st, data)
			if *st != ref {
				t.Fatalf("sha256 state offset %d (tail): mismatch", off)
			}
		}
	}

	// SHA-512：state 按 8 字节对齐
	{
		data := dataPage[ps-128*2:]
		ref := sha512IV
		buf := append([]byte(nil), data...)
		sha512BlockAVX2(&ref, buf)
		for _, off := range []int{0, 8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96, 104, 112, 120, 128, 256} {
			st := (*[8]uint64)(unsafe.Pointer(&statePage[off]))
			*st = sha512IV
			sha512BlockAVX2(st, data)
			if *st != ref {
				t.Fatalf("sha512 state offset %d (head): mismatch", off)
			}
			st = (*[8]uint64)(unsafe.Pointer(&statePage[sp-64-off]))
			*st = sha512IV
			sha512BlockAVX2(st, data)
			if *st != ref {
				t.Fatalf("sha512 state offset %d (tail): mismatch", off)
			}
		}
	}
}

// ---------------------------------------------------------------- 栈帧哨兵 / 栈增长 / 输入只读

// TestASMStackFrameCanary 在调用方栈帧里放哨兵数组，反复用各种长度调用压缩函数，
// 确认没有越界写到调用方的栈帧（压缩函数的栈帧紧挨着调用方 SP 下方）。
func TestASMStackFrameCanary(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	data := make([]byte, 64*128+7)
	rand.New(rand.NewSource(303)).Read(data)

	callWithCanary := func() bool {
		var canary [1024]uint64
		for i := range canary {
			canary[i] = 0x9e3779b97f4a7c15 ^ uint64(i)*0x100000001b3
		}
		h256 := sha256IV
		h512 := sha512IV
		for _, blocks := range []int{1, 2, 3, 5, 8, 16, 40} {
			sha256BlockAVX2(&h256, data[:blocks*64])
			sha512BlockAVX2(&h512, data[:blocks*128])
		}
		for i := range canary {
			if canary[i] != 0x9e3779b97f4a7c15^uint64(i)*0x100000001b3 {
				return false
			}
		}
		_ = h256
		_ = h512
		return true
	}
	for i := 0; i < 8; i++ {
		if !callWithCanary() {
			t.Fatal("压缩函数写坏了调用方栈帧哨兵")
		}
	}
}

// callDeep 用每层 1 KiB 的局部数组递归，把 goroutine 栈撑大 / 逼近增长边界后再调用 fn。
func callDeep(depth int, fn func()) {
	var buf [1024]byte
	buf[0] = byte(depth)
	runtime.KeepAlive(&buf)
	if depth == 0 {
		fn()
		return
	}
	callDeep(depth-1, fn)
}

// TestASMStackGrowthCall 在深递归里调用压缩函数：SHA512 压缩函数栈帧 1408 字节、
// 不是 NOSPLIT，入口由 Go 插入栈增长检查；栈增长会搬移整个栈帧，若入口约定/栈槽有误会算错或崩溃。
func TestASMStackGrowthCall(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	data := make([]byte, 128*3)
	rand.New(rand.NewSource(307)).Read(data)
	want256 := sha256IV
	buf256 := append([]byte(nil), data[:64*2]...)
	sha256BlockAVX2(&want256, buf256)
	want512 := sha512IV
	buf512 := append([]byte(nil), data...)
	sha512BlockAVX2(&want512, buf512)

	for _, depth := range []int{4, 16, 48, 96} {
		var got256 [8]uint32
		var got512 [8]uint64
		callDeep(depth, func() {
			got256 = sha256IV
			sha256BlockAVX2(&got256, data[:64*2])
			got512 = sha512IV
			sha512BlockAVX2(&got512, data)
		})
		if got256 != want256 {
			t.Fatalf("depth=%d sha256 mismatch: got %x want %x", depth, got256, want256)
		}
		if got512 != want512 {
			t.Fatalf("depth=%d sha512 mismatch: got %x want %x", depth, got512, want512)
		}
	}
}

// TestASMInputNotModified 确认压缩函数不会改写输入缓冲区（只读输入）。
func TestASMInputNotModified(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	data := make([]byte, 64*17+64)
	rand.New(rand.NewSource(308)).Read(data)
	orig := append([]byte(nil), data...)
	h256 := sha256IV
	sha256BlockAVX2(&h256, data[:64*17])
	h512 := sha512IV
	sha512BlockAVX2(&h512, data[:128*8])
	if !bytes.Equal(data, orig) {
		t.Fatal("压缩函数改写了输入缓冲区")
	}
}

// ---------------------------------------------------------------- 异步抢占 + GC 压力

// TestASMAsyncPreemptGCStress 在高频 GC 与并发抢占（SIGURG）下反复调用汇编压缩函数与摘要状态机：
// 汇编里把 R14 当通用寄存器用（Go 的 g 寄存器），且栈帧里存有指针；若 ABI/栈帧有问题，
// 在抢占或栈增长时会崩或算出错误哈希。
func TestASMAsyncPreemptGCStress(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	oldGC := debug.SetGCPercent(10)
	defer debug.SetGCPercent(oldGC)

	data := make([]byte, 1<<20+37)
	rand.New(rand.NewSource(304)).Read(data)
	want256 := sha256.Sum256(data)
	want512 := sha512.Sum512(data)
	want224 := sha256.Sum224(data)
	want384 := sha512.Sum384(data)

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // GC + 调度干扰
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				runtime.Gosched()
				runtime.GC()
			}
		}
	}()

	errCh := make(chan string, 32)
	var workers sync.WaitGroup
	for g := 0; g < 4; g++ {
		workers.Add(1)
		go func(g int) {
			defer workers.Done()
			d256 := new(sha256AVX2Digest)
			d224 := new(sha256AVX2Digest)
			d224.is224 = true
			d512 := new(sha512AVX2Digest)
			d384 := new(sha512AVX2Digest)
			d384.is384 = true
			for i := 0; i < 12; i++ {
				d256.Reset()
				d224.Reset()
				d512.Reset()
				d384.Reset()
				// 分两段写，覆盖 nx 缓冲路径
				d256.Write(data[:12345])
				d256.Write(data[12345:])
				d224.Write(data)
				d512.Write(data[:1000])
				d512.Write(data[1000:])
				d384.Write(data)
				if got := d256.Sum(nil); !bytes.Equal(got, want256[:]) {
					errCh <- "sha256 mismatch"
					return
				}
				if got := d224.Sum(nil); !bytes.Equal(got, want224[:]) {
					errCh <- "sha224 mismatch"
					return
				}
				if got := d512.Sum(nil); !bytes.Equal(got, want512[:]) {
					errCh <- "sha512 mismatch"
					return
				}
				if got := d384.Sum(nil); !bytes.Equal(got, want384[:]) {
					errCh <- "sha384 mismatch"
					return
				}
				if i%4 == 0 {
					runtime.Gosched()
				}
			}
		}(g)
	}
	workers.Wait()
	close(stop)
	wg.Wait()
	close(errCh)
	for msg := range errCh {
		t.Fatal(msg)
	}
}

// ---------------------------------------------------------------- 零堆分配

// TestASMNoHeapAllocs 验证汇编压缩函数与摘要状态机的热路径不产生堆分配
// （不把输入/中间状态复制到堆上，也避免 GC 扫描压力）。
func TestASMNoHeapAllocs(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	data := make([]byte, 64*8)
	rand.New(rand.NewSource(305)).Read(data)
	data512 := make([]byte, 128*4)
	rand.New(rand.NewSource(306)).Read(data512)

	st256 := new([8]uint32)
	st512 := new([8]uint64)
	if a := testing.AllocsPerRun(200, func() {
		*st256 = sha256IV
		sha256BlockAVX2(st256, data)
	}); a != 0 {
		t.Errorf("sha256BlockAVX2 allocs = %v, want 0", a)
	}
	if a := testing.AllocsPerRun(200, func() {
		*st512 = sha512IV
		sha512BlockAVX2(st512, data512)
	}); a != 0 {
		t.Errorf("sha512BlockAVX2 allocs = %v, want 0", a)
	}

	d256 := new(sha256AVX2Digest)
	d256.Reset()
	buf256 := make([]byte, 0, 32)
	if a := testing.AllocsPerRun(100, func() {
		d256.Reset()
		d256.Write(data)
		buf256 = d256.Sum(buf256[:0])
	}); a != 0 {
		t.Errorf("sha256 digest Write+Sum allocs = %v, want 0", a)
	}

	d512 := new(sha512AVX2Digest)
	d512.Reset()
	buf512 := make([]byte, 0, 64)
	if a := testing.AllocsPerRun(100, func() {
		d512.Reset()
		d512.Write(data512)
		buf512 = d512.Sum(buf512[:0])
	}); a != 0 {
		t.Errorf("sha512 digest Write+Sum allocs = %v, want 0", a)
	}
}

// ---------------------------------------------------------------- 随机差分

// TestASMRandomizedDifferential 随机长度 / 对齐 / 切分，与 Go 标准库对拍四种 SHA-2 算法。
func TestASMRandomizedDifferential(t *testing.T) {
	if !cpuHasAVX2BMI2() {
		t.Skip("CPU lacks AVX2/BMI2")
	}
	rng := rand.New(rand.NewSource(20260101))
	base := make([]byte, 20000)
	rng.Read(base)

	for i := 0; i < 300; i++ {
		off := rng.Intn(128)
		n := rng.Intn(len(base) - off)
		data := base[off : off+n]

		// SHA-256 / SHA-224
		{
			d := new(sha256AVX2Digest)
			d.Reset()
			rem := data
			for len(rem) > 0 {
				k := 1 + rng.Intn(min(len(rem), 257))
				if rng.Intn(5) == 0 {
					d.Write(nil)
				}
				d.Write(rem[:k])
				rem = rem[k:]
			}
			want := sha256.Sum256(data)
			if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
				t.Fatalf("iter %d sha256 n=%d off=%d: mismatch", i, n, off)
			}
		}
		{
			d := new(sha256AVX2Digest)
			d.is224 = true
			d.Reset()
			d.Write(data)
			want := sha256.Sum224(data)
			if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
				t.Fatalf("iter %d sha224 n=%d off=%d: mismatch", i, n, off)
			}
		}
		// SHA-512 / SHA-384
		{
			d := new(sha512AVX2Digest)
			d.Reset()
			rem := data
			for len(rem) > 0 {
				k := 1 + rng.Intn(min(len(rem), 401))
				if rng.Intn(5) == 0 {
					d.Write(nil)
				}
				d.Write(rem[:k])
				rem = rem[k:]
			}
			want := sha512.Sum512(data)
			if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
				t.Fatalf("iter %d sha512 n=%d off=%d: mismatch", i, n, off)
			}
		}
		{
			d := new(sha512AVX2Digest)
			d.is384 = true
			d.Reset()
			d.Write(data)
			want := sha512.Sum384(data)
			if got := d.Sum(nil); !bytes.Equal(got, want[:]) {
				t.Fatalf("iter %d sha384 n=%d off=%d: mismatch", i, n, off)
			}
		}
	}
}
