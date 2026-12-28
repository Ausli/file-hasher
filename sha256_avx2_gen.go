//go:build ignore

// sha256_avx2_gen.go —— 生成 sha256_avx2_amd64.s 的代码生成器。
//
// 运行方式：
//
//	go run sha256_avx2_gen.go
//
// 生成的汇编实现 SHA-256 压缩函数（单文件单流，AVX2 + BMI1 + BMI2）：
//   - 轮函数按 Intel《Fast SHA-256 Implementations on Intel Architecture Processors》
//     的 BMI 优化写法：RORX 做循环移位、ANDN 算 Ch、LEA 做三操作数加法、
//     Σ0(a) 跨轮流水累加，缩短关键路径。
//   - 消息调度按 4 个字一组向量化：一次处理两个连续块（YMM 的高低 128 位各一个块），
//     调度指令与第一块的轮函数交错发射，第二块直接复用已算好的 W+K。
//   - 第一块的 48 轮 + 调度用 16 轮为一轮的循环（窗口寄存器转 4 次回到原位），
//     第二块的 64 轮用 16 轮为一轮的循环，热代码约 6KB，能放进 CPU 的 uop cache；
//     W+K 存栈上（0..511(SP)），用 R14 作偏移索引，不额外占寄存器。
package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
)

// SHA-256 轮常数
var k256 = [64]uint32{
	0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
	0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
	0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
	0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
	0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
	0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
	0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
	0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
}

// roundRegs 保存 8 个状态寄存器与 5 个临时寄存器的当前名字。
// 每轮结束后状态寄存器轮换（a..h 的名字沿物理寄存器循环移位），
// 临时寄存器 t2/t3 互换角色，与 OpenSSL 的 AVX2 轮函数流水一致。
// 寄存器分配：状态 AX,BX,CX,DX,DI,SI,R8,R9；临时 R10,R11,R12,R13,R15；
// BP 循环期间作 K 表指针，R14 作 W+K 栈偏移索引（p/end 存在栈上）。
type roundRegs struct {
	a, b, c, d, e, f, g, h string
	t0, t1, t2, t3, t4     string
}

func newRoundRegs() *roundRegs {
	return &roundRegs{
		a: "AX", b: "BX", c: "CX", d: "DX", e: "DI", f: "SI", g: "R8", h: "R9",
		t0: "R10", t1: "R11", t2: "R12", t3: "R13", t4: "R15",
	}
}

func (r *roundRegs) rotate() {
	r.a, r.b, r.c, r.d, r.e, r.f, r.g, r.h = r.h, r.a, r.b, r.c, r.d, r.e, r.f, r.g
	r.t2, r.t3 = r.t3, r.t2
}

// round 生成一轮的 24 条指令；W+K 从 (SP + R14 + wkOff) 读取。
func (r *roundRegs) round(wkOff int) []string {
	return []string{
		fmt.Sprintf("ADDL %d(SP)(R14*1), %s", wkOff, r.h), // h += W+K
		fmt.Sprintf("ANDL %s, %s", r.e, r.t4),             // t4 = f & e
		fmt.Sprintf("RORXL $25, %s, %s", r.e, r.t0),
		fmt.Sprintf("RORXL $11, %s, %s", r.e, r.t2),
		fmt.Sprintf("LEAL (%s)(%s*1), %s", r.a, r.t1, r.a), // a += Σ0(a) from prev round
		fmt.Sprintf("LEAL (%s)(%s*1), %s", r.h, r.t4, r.h), // h += f&e
		fmt.Sprintf("ANDNL %s, %s, %s", r.g, r.e, r.t4),    // t4 = g & ^e
		fmt.Sprintf("XORL %s, %s", r.t2, r.t0),
		fmt.Sprintf("RORXL $6, %s, %s", r.e, r.t1),
		fmt.Sprintf("LEAL (%s)(%s*1), %s", r.h, r.t4, r.h), // h += ~e&g  → Ch 完成
		fmt.Sprintf("XORL %s, %s", r.t1, r.t0),             // t0 = Σ1(e)
		fmt.Sprintf("MOVL %s, %s", r.a, r.t2),              // t2 = a
		fmt.Sprintf("RORXL $22, %s, %s", r.a, r.t4),
		fmt.Sprintf("LEAL (%s)(%s*1), %s", r.h, r.t0, r.h), // h += Σ1(e) → h = T1
		fmt.Sprintf("XORL %s, %s", r.b, r.t2),              // t2 = a^b
		fmt.Sprintf("RORXL $13, %s, %s", r.a, r.t1),
		fmt.Sprintf("RORXL $2, %s, %s", r.a, r.t0),
		fmt.Sprintf("LEAL (%s)(%s*1), %s", r.d, r.h, r.d), // d += T1 → new e
		fmt.Sprintf("ANDL %s, %s", r.t2, r.t3),            // t3 = (b^c)&(a^b)
		fmt.Sprintf("XORL %s, %s", r.t4, r.t1),
		fmt.Sprintf("XORL %s, %s", r.b, r.t3),              // t3 = Maj(a,b,c)
		fmt.Sprintf("XORL %s, %s", r.t0, r.t1),             // t1 = Σ0(a)，下一轮累加
		fmt.Sprintf("LEAL (%s)(%s*1), %s", r.h, r.t3, r.h), // h += Maj
		fmt.Sprintf("MOVL %s, %s", r.e, r.t4),              // t4 = e（下一轮的 f）
	}
}

// schedGroup 生成一组（4 个字）的向量化消息调度指令（29 条 + K 加法 + 存栈）。
// win 的 4 个 YMM 寄存器是滚动窗口；g 是本轮 16 轮里的组号 0..3：
//   - K 常数从 (BP + 32*g) 读（BP 指向本轮第 4 组的 K，即 K[16..19] + 迭代偏移）
//   - 算出的 W+K 写到栈 (128 + 32*g)(SP)(R14*1)（R14 是本轮 WK 基址偏移）
//
// 思路：W[t..t+3] = W[t-16..t-13] + σ0(W[t-15..t-12]) + W[t-7..t-4] + σ1(W[t-2..t-1] 与刚算出的 W[t..t+1])。
// σ1 的两段都用 64 位右移技巧：把一个 32 位字复制到 64 位通道的高低两半（v = x<<32|x），
// 则 v>>17 的低 32 位正好是 ROTR17(x)，v>>19 的低 32 位是 ROTR19(x)，再异或 SHR10 就得到 σ1(x)；
// 用 VPSHUFB 把结果摆到需要的位置（并清零另一半），省掉一半移位/或运算。
// 返回的 newWin 是滚动后的窗口（把新组放回最旧的寄存器，免去搬运）。
func schedGroup(win [4]string, g int) (instrs []string, newWin [4]string) {
	w0, w1, w2, w3 := win[0], win[1], win[2], win[3]
	t0, t1, t2, t3, t4, t5 := "Y8", "Y9", "Y10", "Y11", "Y12", "Y13"
	koff := 32 * g
	soff := 128 + 32*g
	instrs = []string{
		// t0 = W[t-16..t-13] + W[t-7..t-4]；t1 = W[t-15..t-12]
		fmt.Sprintf("VPALIGNR $4, %s, %s, %s", w2, w3, t0),
		fmt.Sprintf("VPADDD %s, %s, %s", w0, t0, t0),
		fmt.Sprintf("VPALIGNR $4, %s, %s, %s", w0, w1, t1),
		// σ0(t1) = ROTR7 ^ ROTR18 ^ SHR3 → t1
		fmt.Sprintf("VPSRLD $7, %s, %s", t1, t2),
		fmt.Sprintf("VPSLLD $25, %s, %s", t1, t3),
		fmt.Sprintf("VPOR %s, %s, %s", t2, t3, t3),
		fmt.Sprintf("VPSRLD $18, %s, %s", t1, t2),
		fmt.Sprintf("VPSRLD $3, %s, %s", t1, t4),
		fmt.Sprintf("VPSLLD $14, %s, %s", t1, t1),
		fmt.Sprintf("VPXOR %s, %s, %s", t1, t3, t3),
		fmt.Sprintf("VPXOR %s, %s, %s", t2, t3, t3),
		fmt.Sprintf("VPXOR %s, %s, %s", t4, t3, t1),
		// t0 = P = W[-16..-13] + W[-7..-4] + σ0
		fmt.Sprintf("VPADDD %s, %s, %s", t1, t0, t0),
		// 第一段 σ1：A=W[t-2], B=W[t-1]，复制到 64 位通道 → [σ1(A), σ1(B), 0, 0]
		fmt.Sprintf("VPSHUFD $0xFA, %s, %s", w3, t2),
		fmt.Sprintf("VPSRLD $10, %s, %s", t2, t4),
		fmt.Sprintf("VPSRLQ $19, %s, %s", t2, t3),
		fmt.Sprintf("VPSRLQ $17, %s, %s", t2, t2),
		fmt.Sprintf("VPXOR %s, %s, %s", t3, t2, t2),
		fmt.Sprintf("VPXOR %s, %s, %s", t2, t4, t4),
		fmt.Sprintf("VPSHUFB ·sha256Shuf00BA(SB), %s, %s", t4, t4),
		// t0 = [W[t], W[t+1], P[2], P[3]]
		fmt.Sprintf("VPADDD %s, %s, %s", t4, t0, t0),
		// 第二段 σ1：把刚算出的 W[t], W[t+1] 复制到 64 位通道 → [0, 0, σ1(W[t]), σ1(W[t+1])]
		fmt.Sprintf("VPSHUFD $0x50, %s, %s", t0, t2),
		fmt.Sprintf("VPSRLD $10, %s, %s", t2, t5),
		fmt.Sprintf("VPSRLQ $19, %s, %s", t2, t3),
		fmt.Sprintf("VPSRLQ $17, %s, %s", t2, t2),
		fmt.Sprintf("VPXOR %s, %s, %s", t3, t2, t2),
		fmt.Sprintf("VPXOR %s, %s, %s", t2, t5, t5),
		fmt.Sprintf("VPSHUFB ·sha256ShufDC00(SB), %s, %s", t5, t5),
		// 新的一组 W[t..t+3] 写回最旧的窗口寄存器 w0
		fmt.Sprintf("VPADDD %s, %s, %s", t0, t5, w0),
		// W+K 存栈：低 128 位（块 A）与高 128 位（块 B）各 16 字节
		fmt.Sprintf("VPADDD %d(BP), %s, %s", koff, w0, t0),
		fmt.Sprintf("VMOVDQU %s, %d(SP)(R14*1)", t0, soff),
	}
	newWin = [4]string{w1, w2, w3, w0}
	return instrs, newWin
}

// interleave 把 sched 均匀地插入 rounds 的指令之间，避免调度指令扎堆发射。
func interleave(rounds, sched []string) []string {
	if len(sched) == 0 {
		return rounds
	}
	out := make([]string, 0, len(rounds)+len(sched))
	si := 0
	for i, ins := range rounds {
		out = append(out, ins)
		for si < len(sched) && si*len(rounds) <= (i+1)*len(sched) {
			out = append(out, sched[si])
			si++
		}
	}
	for ; si < len(sched); si++ {
		out = append(out, sched[si])
	}
	return out
}

func emit(out *bytes.Buffer, lines ...string) {
	for _, l := range lines {
		fmt.Fprintf(out, "\t%s\n", l)
	}
}

func emitInitRoundRegs(out *bytes.Buffer) {
	// 轮函数初始化：t1 = 0（Σ0 累加器）、t3 = b^c、t4 = f
	emit(out, "XORL R11, R11", "MOVL BX, R13", "XORL CX, R13", "MOVL SI, R15")
}

// emitBlockALoopBody 生成块 A 的 16 轮循环体：16 轮轮函数 + 4 组消息调度交错。
// 窗口寄存器转 4 次回到原位，寄存器名在每轮循环里保持一致。
func emitBlockALoopBody(out *bytes.Buffer) {
	window := [4]string{"Y4", "Y5", "Y6", "Y7"}
	regs := newRoundRegs()
	for g := 0; g < 4; g++ {
		sched, newWin := schedGroup(window, g)
		window = newWin
		var roundInstrs []string
		for k := 0; k < 4; k++ {
			rr := g*4 + k
			off := 32*(rr/4) + 4*(rr%4)
			roundInstrs = append(roundInstrs, regs.round(off)...)
			regs.rotate()
		}
		emit(out, interleave(roundInstrs, sched)...)
	}
}

// emitPlain16Rounds 生成 16 轮无调度的轮函数（块 A 的最后 16 轮 / 块 B 的循环体）。
// W+K 的组内偏移固定为 32*(r/4)+4*(r%4)，基址由 R14 给出。
func emitPlain16Rounds(out *bytes.Buffer) {
	regs := newRoundRegs()
	for r := 0; r < 16; r++ {
		off := 32*(r/4) + 4*(r%4)
		emit(out, regs.round(off)...)
		regs.rotate()
	}
}

func emitFinalize(out *bytes.Buffer) {
	emit(out,
		"ADDL R11, AX", // 加上最后一轮还没累加的 Σ0(a)
		"MOVQ state+0(FP), R10",
		"ADDL 0(R10), AX",
		"ADDL 4(R10), BX",
		"ADDL 8(R10), CX",
		"ADDL 12(R10), DX",
		"ADDL 16(R10), DI",
		"ADDL 20(R10), SI",
		"ADDL 24(R10), R8",
		"ADDL 28(R10), R9",
		"MOVL AX, 0(R10)",
		"MOVL BX, 4(R10)",
		"MOVL CX, 8(R10)",
		"MOVL DX, 12(R10)",
		"MOVL DI, 16(R10)",
		"MOVL SI, 20(R10)",
		"MOVL R8, 24(R10)",
		"MOVL R9, 28(R10)",
	)
}

func main() {
	var out bytes.Buffer
	out.WriteString(`// 代码由 sha256_avx2_gen.go 生成，请勿手工修改；改生成器后运行 go run sha256_avx2_gen.go 重新生成。
//
// func sha256BlockAVX2(state *[8]uint32, data []byte)
// 处理 data（长度必须是 64 的倍数），把压缩结果累加进 state（大端输出由调用方负责）。
// 要求 CPU 支持 AVX2 + BMI1 + BMI2（调用前由 Go 侧检测），不依赖 SHA-NI。

#include "textflag.h"
#include "funcdata.h"

`)
	// 字节序翻转掩码：每个 128 位通道内把 4 字节逆序
	out.WriteString("// 字节序翻转掩码（每个 128 位通道 16 字节，两块共用）\n")
	out.WriteString("GLOBL ·sha256BswapMask(SB), RODATA|NOPTR, $32\n")
	for i, v := range []uint64{0x0405060700010203, 0x0c0d0e0f08090a0b, 0x0405060700010203, 0x0c0d0e0f08090a0b} {
		fmt.Fprintf(&out, "DATA ·sha256BswapMask+%d(SB)/8, $0x%016x\n", i*8, v)
	}
	// 轮常数：每组 4 个 K 复制两份（YMM 高低通道各一份，两个块共用）
	out.WriteString("\n// SHA-256 轮常数 K256：每 4 个常数复制到 YMM 的两个 128 位通道\n")
	out.WriteString("GLOBL ·sha256K256x2(SB), RODATA|NOPTR, $512\n")
	for g := 0; g < 16; g++ {
		for lane := 0; lane < 2; lane++ {
			for j := 0; j < 4; j++ {
				off := g*32 + lane*16 + j*4
				fmt.Fprintf(&out, "DATA ·sha256K256x2+%d(SB)/4, $0x%08x\n", off, k256[g*4+j])
			}
		}
	}
	// σ1 的 64 位移位技巧用的 VPSHUFB 掩码：每个 128 位通道一份
	// 00BA：取低 64 位里的两个 32 位字（第 0 个字放 dword0、第 2 个字放 dword1），高 64 位清零
	out.WriteString("\n// σ1 阶段一：取 [σ1(A), σ1(B)] 放到通道 0、1，通道 2、3 清零\n")
	out.WriteString("GLOBL ·sha256Shuf00BA(SB), RODATA|NOPTR, $32\n")
	for _, off := range []int{0, 16} {
		fmt.Fprintf(&out, "DATA ·sha256Shuf00BA+%d(SB)/8, $0x0b0a090803020100\n", off)
		fmt.Fprintf(&out, "DATA ·sha256Shuf00BA+%d(SB)/8, $0xffffffffffffffff\n", off+8)
	}
	// DC00：高 64 位里的两个 32 位字放到通道 2、3，低 64 位清零
	out.WriteString("\n// σ1 阶段二：取 [σ1(T0), σ1(T1)] 放到通道 2、3，通道 0、1 清零\n")
	out.WriteString("GLOBL ·sha256ShufDC00(SB), RODATA|NOPTR, $32\n")
	for _, off := range []int{0, 16} {
		fmt.Fprintf(&out, "DATA ·sha256ShufDC00+%d(SB)/8, $0xffffffffffffffff\n", off)
		fmt.Fprintf(&out, "DATA ·sha256ShufDC00+%d(SB)/8, $0x0b0a090803020100\n", off+8)
	}

	out.WriteString(`
// func sha256BlockAVX2(state *[8]uint32, data []byte)
// 栈帧布局：
//
//	0..511(SP)  16 组 W+K（每组 32 字节：块 A 的 4 个字 + 块 B 的 4 个字）
//	512(SP)     当前读指针 p（轮函数循环期间 BP/R14 另有用途，先存这里）
//	520(SP)     数据结束指针 end
//
// 寄存器：状态 A..H = AX,BX,CX,DX,DI,SI,R8,R9；临时 = R10,R11,R12,R13,R15；
// 轮函数循环期间 BP = K256 表指针，R14 = W+K 栈偏移索引。
TEXT ·sha256BlockAVX2(SB), NOSPLIT, $528-32
	NO_LOCAL_POINTERS
	MOVQ data_base+8(FP), BP
	MOVQ data_len+16(FP), CX
	CMPQ CX, $64
	JLT  done
	LEAQ (BP)(CX*1), R14 // end = data_base + len

	// 载入初始 hash 状态：A..H = AX,BX,CX,DX,DI,SI,R8,R9
	MOVQ state+0(FP), R10
	MOVL 0(R10), AX
	MOVL 4(R10), BX
	MOVL 8(R10), CX
	MOVL 12(R10), DX
	MOVL 16(R10), DI
	MOVL 20(R10), SI
	MOVL 24(R10), R8
	MOVL 28(R10), R9

pair_loop:
	// 剩余恰好 64 字节 → 单块路径（第二通道也载入同一块，只做第一块的轮函数）
	LEAQ 64(BP), R10
	CMPQ R10, R14
	JNE  load_pair
	VMOVDQU 0(BP), Y0
	VMOVDQU 32(BP), Y1
	VMOVDQU 0(BP), Y2
	VMOVDQU 32(BP), Y3
	JMP  loaded
load_pair:
	VMOVDQU 0(BP), Y0
	VMOVDQU 32(BP), Y1
	VMOVDQU 64(BP), Y2
	VMOVDQU 96(BP), Y3
loaded:
	VMOVDQU ·sha256BswapMask(SB), Y14
	VPSHUFB Y14, Y0, Y0
	VPSHUFB Y14, Y1, Y1
	VPSHUFB Y14, Y2, Y2
	VPSHUFB Y14, Y3, Y3
	// 把两块的数据转置成 YMM 通道形式：低 128 位 = 块 A，高 128 位 = 块 B
	VPERM2I128 $0x20, Y2, Y0, Y4 // W[0..3]
	VPERM2I128 $0x31, Y2, Y0, Y5 // W[4..7]
	VPERM2I128 $0x20, Y3, Y1, Y6 // W[8..11]
	VPERM2I128 $0x31, Y3, Y1, Y7 // W[12..15]
	// 前 4 组 W+K 写入栈
	VPADDD ·sha256K256x2+0(SB), Y4, Y8
	VMOVDQU Y8, 0(SP)
	VPADDD ·sha256K256x2+32(SB), Y5, Y8
	VMOVDQU Y8, 32(SP)
	VPADDD ·sha256K256x2+64(SB), Y6, Y8
	VMOVDQU Y8, 64(SP)
	VPADDD ·sha256K256x2+96(SB), Y7, Y8
	VMOVDQU Y8, 96(SP)

	// 轮函数循环期间要借用 BP/R14，先把 p/end 存到栈上
	MOVQ BP, 512(SP)
	MOVQ R14, 520(SP)

	// ---------------- 块 A：64 轮，前 48 轮与消息调度交错 ----------------
`)
	emitInitRoundRegs(&out)
	emit(&out,
		"LEAQ ·sha256K256x2+128(SB), BP", // K[16..19] 起（第 4 组）
		"XORL R14, R14",                  // WK 偏移索引 = 0
	)
	out.WriteString("block_a_loop:\n")
	emitBlockALoopBody(&out)
	emit(&out,
		"ADDQ $128, BP",
		"ADDQ $128, R14",
		"CMPQ R14, $384",
		"JB   block_a_loop",
	)
	// 块 A 最后 16 轮（W[48..63]+K，无调度）：R14 此时为 384
	emitPlain16Rounds(&out)
	emitFinalize(&out)
	out.WriteString(`
	// 恢复 p/end；单块路径在这里直接结束
	MOVQ 512(SP), BP
	MOVQ 520(SP), R14
	LEAQ 64(BP), R10
	CMPQ R10, R14
	JE   done

	// ---------------- 块 B：64 轮（消息调度已在块 A 阶段算好） ----------------
`)
	emitInitRoundRegs(&out)
	emit(&out, "MOVQ $16, R14") // 块 B 的 W+K 每组偏移 +16
	out.WriteString("block_b_loop:\n")
	emitPlain16Rounds(&out)
	emit(&out,
		"ADDQ $128, R14",
		"CMPQ R14, $528",
		"JB   block_b_loop",
	)
	emitFinalize(&out)
	out.WriteString(`
	ADDQ $128, BP
	MOVQ 520(SP), R14
	CMPQ BP, R14
	JB   pair_loop

done:
	VZEROUPPER
	RET
`)

	// 简单校验：生成结果里不应有未替换的占位
	if strings.Contains(out.String(), "%!") {
		fmt.Fprintln(os.Stderr, "generated output contains formatting errors")
		os.Exit(1)
	}
	if err := os.WriteFile("sha256_avx2_amd64.s", out.Bytes(), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("wrote sha256_avx2_amd64.s (%d bytes)\n", out.Len())
}
