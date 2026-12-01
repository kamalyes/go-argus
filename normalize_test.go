/*
 * @Author: kamalyes 501893067@qq.com
 * @Date: 2026-12-01 00:00:00
 * @LastEditors: kamalyes 501893067@qq.com
 * @LastEditTime: 2026-12-01 00:00:00
 * @FilePath: \go-argus\normalize_test.go
 * @Description:
 *
 * Copyright (c) 2026 by kamalyes, All Rights Reserved.
 */
package validator

import "testing"

func TestNormalize(t *testing.T) {
	type nested struct {
		Value string `normalize:"trim"`
	}
	type request struct {
		Name    string  `normalize:"trim"`
		Mime    string  `normalize:"trim,default=application/octet-stream"`
		Lower   string  `normalize:"trim,lower"`
		Upper   string  `normalize:"trim,upper"`
		Nested  *nested `normalize:"-"`
		Items   []*nested
		Ignored string
	}
	req := &request{
		Name: "  hello.txt  ", Mime: "  ", Lower: "  MiXeD  ", Upper: "  mixed  ",
		Nested: &nested{Value: "  nested  "},
		Items:  []*nested{{Value: "  one  "}, {Value: "  two  "}},
	}
	if err := Normalize(req); err != nil {
		t.Fatal(err)
	}
	if req.Name != "hello.txt" || req.Mime != "application/octet-stream" || req.Lower != "mixed" || req.Upper != "MIXED" {
		t.Fatalf("top-level = %+v", req)
	}
	if req.Nested.Value != "nested" || req.Items[0].Value != "one" || req.Items[1].Value != "two" {
		t.Fatalf("nested = %+v", req)
	}
	if req.Ignored != "" {
		t.Fatalf("untagged field changed: %q", req.Ignored)
	}
}

func TestNormalizeKeepsDefaultWhenPresent(t *testing.T) {
	type request struct {
		Mime string `normalize:"trim,default=application/octet-stream"`
	}
	req := &request{Mime: " text/plain "}
	if err := Normalize(req); err != nil {
		t.Fatal(err)
	}
	if req.Mime != "text/plain" {
		t.Fatalf("mime = %q", req.Mime)
	}
}

func TestNormalizeNil(t *testing.T) {
	var req *struct{ Name string }
	if err := Normalize(req); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeStringSlice(t *testing.T) {
	type request struct {
		IDs   []string `normalize:"trim,unique"`
		Plain []string
	}
	req := &request{IDs: []string{" a ", "b", "a", "", " b "}, Plain: []string{" keep "}}
	if err := Normalize(req); err != nil {
		t.Fatal(err)
	}
	if len(req.IDs) != 2 || req.IDs[0] != "a" || req.IDs[1] != "b" {
		t.Fatalf("ids = %#v", req.IDs)
	}
	if len(req.Plain) != 1 || req.Plain[0] != " keep " {
		t.Fatalf("plain = %#v", req.Plain)
	}
}

func TestNormalizeStringSliceDedupeKeepsFirstSeenOrder(t *testing.T) {
	type request struct {
		IDs []string `normalize:"trim,dedupe"`
	}
	req := &request{IDs: []string{" b ", "a", "b", "", " a "}}
	if err := Normalize(req); err != nil {
		t.Fatal(err)
	}
	want := []string{"b", "a"}
	if len(req.IDs) != len(want) || req.IDs[0] != want[0] || req.IDs[1] != want[1] {
		t.Fatalf("ids = %#v, want %#v", req.IDs, want)
	}
}

func TestUniqueStrings(t *testing.T) {
	got := UniqueStrings([]string{"b", "a", "b", "c", "a"})
	want := []string{"b", "a", "c"}
	if len(got) != len(want) {
		t.Fatalf("got = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got = %#v, want %#v", got, want)
		}
	}
	if empty := UniqueStrings(nil); empty != nil {
		t.Fatalf("nil = %#v", empty)
	}
}

func TestNormalizeChanged(t *testing.T) {
	type request struct {
		Name string   `normalize:"trim"`
		IDs  []string `normalize:"trim,unique"`
	}
	req := &request{Name: " x ", IDs: []string{" b ", "a", "b"}}
	changed, err := NormalizeChanged(req)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected a change")
	}
	if req.Name != "x" || len(req.IDs) != 2 || req.IDs[0] != "a" || req.IDs[1] != "b" {
		t.Fatalf("normalized = %+v", req)
	}

	clean := &request{Name: "x", IDs: []string{"a", "b"}}
	changed, err = NormalizeChanged(clean)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Fatal("expected no change")
	}
}

func TestNormalizeUntypedNil(t *testing.T) {
	changed, err := NormalizeChanged(nil)
	if err != nil || changed {
		t.Fatalf("NormalizeChanged(nil) = %v, %v", changed, err)
	}
}

// 自引用的指针只访问一次，不会无限递归
func TestNormalizeCycle(t *testing.T) {
	type node struct {
		Name string `normalize:"trim"`
		Next *node
	}
	n := &node{Name: "  a  "}
	n.Next = n
	changed, err := NormalizeChanged(n)
	if err != nil || !changed || n.Name != "a" {
		t.Fatalf("changed=%v err=%v name=%q", changed, err, n.Name)
	}
}

// 未导出字段与按值传入（不可寻址）的结构体都不可写，原样跳过
func TestNormalizeSkipsUnsettable(t *testing.T) {
	type request struct {
		Name    string `normalize:"trim"`
		private string `normalize:"trim"`
	}
	req := &request{Name: " a ", private: " b "}
	if err := Normalize(req); err != nil {
		t.Fatal(err)
	}
	if req.Name != "a" || req.private != " b " {
		t.Fatalf("req = %+v", req)
	}
	byValue := request{Name: " a "}
	changed, err := NormalizeChanged(byValue)
	if err != nil || changed {
		t.Fatalf("by value: changed=%v err=%v", changed, err)
	}
}

type benchNormalizeNested struct {
	Value string `normalize:"trim"`
}

type benchNormalizeRequest struct {
	Name    string                  `json:"name" normalize:"trim,lower"`
	Mime    string                  `json:"mime" normalize:"trim,default=application/octet-stream"`
	Count   int                     `json:"count"`
	Nested  *benchNormalizeNested   `json:"nested"`
	Items   []*benchNormalizeNested `json:"items"`
	IDs     []string                `json:"ids" normalize:"trim,dedupe"`
	Ignored string                  `json:"ignored"`
}

func newBenchNormalizeRequest() *benchNormalizeRequest {
	return &benchNormalizeRequest{
		Name:   "  Hello.TXT  ",
		Mime:   "  ",
		Count:  1,
		Nested: &benchNormalizeNested{Value: "  nested  "},
		Items:  []*benchNormalizeNested{{Value: " one "}, {Value: " two "}},
		IDs:    []string{" a ", "b", "a", "c"},
	}
}

func BenchmarkNormalize(b *testing.B) {
	req := newBenchNormalizeRequest()
	b.ReportAllocs()
	b.Cleanup(func() {
		if err := Normalize(req); err != nil {
			b.Fatal(err)
		}
	})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req.Name = "  Hello.TXT  "
		req.Mime = "  "
		req.IDs = []string{" a ", "b", "a", "c"}
		if err := Normalize(req); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkNormalizeUnchanged(b *testing.B) {
	req := &benchNormalizeRequest{
		Name:   "hello.txt",
		Mime:   "text/plain",
		Nested: &benchNormalizeNested{Value: "nested"},
		Items:  []*benchNormalizeNested{{Value: "one"}, {Value: "two"}},
		IDs:    []string{"a", "b", "c"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if changed, err := NormalizeChanged(req); err != nil || changed {
			b.Fatalf("changed=%v err=%v", changed, err)
		}
	}
}

// 标签动作严格按书写顺序执行，default 与 lower/upper 的先后会改变结果
// [EN] Tag steps run strictly in declaration order; default vs lower/upper ordering changes the result
func TestNormalizeTagOrderSemantics(t *testing.T) {
	type request struct {
		LowerAfterDefault string `normalize:"default=A,lower"`
		DefaultAfterLower string `normalize:"lower,default=A"`
		SpacedDefault     string `normalize:"default= x ,trim"`
		UnknownParts      string `normalize:" trim , unknown , , upper "`
	}
	req := &request{}
	if err := Normalize(req); err != nil {
		t.Fatal(err)
	}
	if req.LowerAfterDefault != "a" || req.DefaultAfterLower != "A" ||
		req.SpacedDefault != "x" || req.UnknownParts != "" {
		t.Fatalf("normalized = %+v", req)
	}
}

// 超过栈缓冲阈值（8）的字符串切片仍按 unique/dedupe 语义整理
// [EN] String slices above the stack buffer threshold (8) still honor unique/dedupe semantics
func TestNormalizeStringSliceLarge(t *testing.T) {
	type request struct {
		Unique []string `normalize:"trim,unique"`
		Dedupe []string `normalize:"trim,dedupe"`
	}
	req := &request{
		Unique: []string{" j ", "a", "i", " c", "b", "h", "d ", " g", "f", "e", "a"},
		Dedupe: []string{" j ", "a", "i", " c", "b", "h", "d ", " g", "f", "e", "a", "z", "z", "y", "x", "w", "v", "u"},
	}
	changed, err := NormalizeChanged(req)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if len(req.Unique) != 10 || req.Unique[0] != "a" || req.Unique[9] != "j" {
		t.Fatalf("unique = %v", req.Unique)
	}
	wantDedupe := []string{"j", "a", "i", "c", "b", "h", "d", "g", "f", "e", "z", "y", "x", "w", "v", "u"}
	if len(req.Dedupe) != len(wantDedupe) {
		t.Fatalf("dedupe len = %d, want %d: %v", len(req.Dedupe), len(wantDedupe), req.Dedupe)
	}
	for i := range wantDedupe {
		if req.Dedupe[i] != wantDedupe[i] {
			t.Fatalf("dedupe[%d] = %q, want %q (%v)", i, req.Dedupe[i], wantDedupe[i], req.Dedupe)
		}
	}
}

// 超过 8 层的指针环走溢出 map 记录访问，仍需终止且只整理一次
// [EN] Pointer cycles deeper than 8 use the overflow map and must still terminate after one visit
func TestNormalizeDeepPointerCycle(t *testing.T) {
	type node struct {
		Name string `normalize:"trim"`
		Next *node
	}
	nodes := make([]*node, 10)
	for i := range nodes {
		nodes[i] = &node{Name: "  n  "}
		if i > 0 {
			nodes[i-1].Next = nodes[i]
		}
	}
	nodes[len(nodes)-1].Next = nodes[0]
	changed, err := NormalizeChanged(nodes[0])
	if err != nil || !changed || nodes[0].Name != "n" {
		t.Fatalf("changed=%v err=%v name=%q", changed, err, nodes[0].Name)
	}
}

// map 只递归指针值，值类型元素不可寻址
func TestNormalizeMapValues(t *testing.T) {
	type item struct {
		Value string `normalize:"trim"`
	}
	type request struct {
		ByPtr   map[string]*item
		ByValue map[string]item
	}
	req := &request{
		ByPtr:   map[string]*item{"a": {Value: "  x  "}},
		ByValue: map[string]item{"b": {Value: "  y  "}},
	}
	changed, err := NormalizeChanged(req)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if req.ByPtr["a"].Value != "x" || req.ByValue["b"].Value != "  y  " {
		t.Fatalf("req = %+v / %+v", req.ByPtr["a"], req.ByValue["b"])
	}
	unchanged := &request{ByPtr: map[string]*item{"a": {Value: "x"}}}
	if changed, _ := NormalizeChanged(unchanged); changed {
		t.Fatal("already normalized map reported a change")
	}
}

func TestNormalizeStringSliceEdges(t *testing.T) {
	type request struct {
		Empty []string `normalize:"trim,unique"`
		Codes []string `normalize:"lower"`
	}
	req := &request{Empty: []string{}, Codes: []string{"A", "b"}}
	changed, err := NormalizeChanged(req)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	// 长度不变、元素被改写也要报告变化
	if len(req.Empty) != 0 || req.Codes[0] != "a" || req.Codes[1] != "b" {
		t.Fatalf("req = %+v", req)
	}
	if changed, _ := NormalizeChanged(req); changed {
		t.Fatal("second pass reported a change")
	}
}
