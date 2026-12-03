package main

import (
	"fmt"
	"strings"
)
// getTFListBacktrack 用回溯法生成 topic filter 列表
// 结果集合与原算法一致，但输出顺序可能不同。
func getTFListBacktrack(topic string) []string {
	var li []string
	elist := strings.Split(topic, "/")
	n := len(elist)

	// 原算法第一条总是原始 topic
	li = append(li, topic)

	// cur 是当前正在构造的切片（共享、可恢复）
	cur := make([]string, n)
	copy(cur, elist)

	// 回溯：枚举每个位置选择 "保持原样" 或 "+"
	// 与原递归的语义对应：对每个 pos，输出两种模式
	var dfs func(pos int)
	dfs = func(pos int) {
		if pos >= n {
			return
		}

		// —— 对应原逻辑：tl1 = cur 且 tl1[pos] = '+' ——
		// 输出：把 pos 替换为 '+' 后的完整 topic
		orig := cur[pos] // 保存现场，用于回溯
		cur[pos] = "+"
		li = append(li, strings.Join(cur, "/"))
		// 输出：截断到 pos 后加 '#'
		// 即 cur[0:pos] + "#"，这里 cur[0:pos] 是当前状态
		tlx := make([]string, pos, pos+1)
		copy(tlx, cur[:pos])
		tlx = append(tlx, "#")
		li = append(li, strings.Join(tlx, "/"))

		// —— 分支 1：沿 tl0 继续（pos 保持原值），即下面直接递归 pos+1 前不替换 ——
		// 先沿 tl0 深入（cur[pos] 恢复为 orig）
		cur[pos] = orig
		dfs(pos + 1)

		// —— 分支 2：沿 tl1 继续（cur[pos] = '+'），再深入 ——
		cur[pos] = "+"
		dfs(pos + 1)

		// 恢复现场
		cur[pos] = orig
	}

	dfs(0)
	return li
}
// ---------- 简单自测 ----------

func main() {
	for _, topic := range []string{
		"a",
		"a/b",
		"a/b/c",
		"a/b/c/d",
		"/a/b/c/d",
	} {
		li := getTFListBacktrack(topic)
		fmt.Printf("topic: %s len:%d\n", topic, len(li))
		for _, f := range li {
			fmt.Printf("  %s\n", f)
		}
		fmt.Println()
	}
}