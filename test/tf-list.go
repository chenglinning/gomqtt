package main

import (
	"fmt"
	"strings"
)

// frame 表示递归调用栈中的一帧
type frame struct {
	tlist []string // 当前层传入的切片（独立副本）
	pos   int      // 当前层的位置
}

// enumerateTopicFilterIter 用显式栈迭代模拟原递归 enumerateTopicFilter。
//
// 与原递归完全等价（包括输出顺序）：
//   - 每个 pos < n 的帧，先输出 tl1[pos]='+' 的形式，再输出 tl1[0:pos]+["#"] 的形式；
//   - 然后按 tl0 → tl1 的顺序深入（DFS，左分支优先）。
func enumerateTopicFilterIter(tlist []string, pos, n int, li *[]string) {
	// 初始帧：复制一份，避免修改调用方切片
	init := make([]string, len(tlist))
	copy(init, tlist)

	stack := []frame{{tlist: init, pos: pos}}

	for len(stack) > 0 {
		// 出栈（LIFO）
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		if f.pos >= n {
			continue // 对应递归的 else { return }
		}

		// 复制出 tl0 / tl1，保证两条分支独立
		tl0 := make([]string, len(f.tlist))
		copy(tl0, f.tlist)
		tl1 := make([]string, len(f.tlist))
		copy(tl1, f.tlist)

		// tl1[pos] = '+'
		tl1[f.pos] = "+"
		*li = append(*li, strings.Join(tl1, "/"))

		// tlx = tl1[0:pos] + ["#"]
		tlx := make([]string, f.pos, f.pos+1)
		copy(tlx, tl1[:f.pos])
		tlx = append(tlx, "#")
		*li = append(*li, strings.Join(tlx, "/"))

		nextPos := f.pos + 1

		// 递归顺序是 tl0 先、tl1 后；栈是 LIFO，
		// 所以要后进先出 → 先压 tl1，再压 tl0。
		stack = append(stack, frame{tlist: tl1, pos: nextPos})
		stack = append(stack, frame{tlist: tl0, pos: nextPos})
	}
}

// dedupKeepOrder 对字符串切片做保序去重
func dedupKeepOrder(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := in[:0]
	for _, s := range in {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}

// getTFListIter 是原 getTFList 的迭代等价实现（含保序去重）。
func getTFListIter(topic string) []string {
	var li []string
	elist := strings.Split(topic, "/")
	li = append(li, topic)
	enumerateTopicFilterIter(elist, 0, len(elist), &li)
	return dedupKeepOrder(li)
//    return li
}

// ---------- 简单自测 ----------

func main() {
	for _, topic := range []string{
		"sport/tennis/player1",
		"sport/tennis/player1/ranking",
		"sport",
		"a/b",
		"a/b/c/d",
	} {
		fmt.Printf("topic: %s\n", topic)
		for _, f := range getTFListIter(topic) {
			fmt.Printf("  %s\n", f)
		}
		fmt.Println()
	}
}