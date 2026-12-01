/*
 * @Author: kamalyes 501893067@qq.com
 * @Date: 2026-12-01 00:00:00
 * @LastEditors: kamalyes 501893067@qq.com
 * @LastEditTime: 2026-12-01 00:00:00
 * @FilePath: \go-argus\normalize.go
 * @Description: normalize 标签：校验前按字段标签就地整理字符串（trim/lower/upper/default/unique/dedupe）
 *
 * Copyright (c) 2026 by kamalyes, All Rights Reserved.
 */

package validator

import (
	"reflect"
	"slices"
	"strings"
	"sync"
)

// Normalize 按字段上的 normalize 标签就地整理字符串：trim / lower / upper / default=... / unique / dedupe
//
// 校验只判断值合不合法，不改值；文件名、MIME 这类需要去空白、补默认值的字段，用这个函数在
// 校验前统一处理一次，业务里就不必逐个 strings.TrimSpace。标签写在 proto 的 @inject_tag 里：
//
//	@inject_tag: validate:"required,max=255" normalize:"trim"
//	@inject_tag: validate:"max=128" normalize:"trim,default=application/octet-stream"
//	@inject_tag: validate:"max=100,dive,required,max=64" normalize:"trim,unique"
//	@inject_tag: validate:"max=100,dive,required,max=64" normalize:"trim,dedupe"
//
// 只处理导出字段与字符串；字符串切片按同一组规则逐项整理，unique 排序去重，dedupe 保序去重；
// 嵌套消息、切片、数组会递归，map 只递归指针值
//
// [EN] Normalizes string fields in place from their normalize tag: trim, lower, upper, default=..., unique
// and dedupe. Validation only judges values; fields such as file names and MIME types that need trimming
// or a default are handled here once, before validation, so business code does not call strings.TrimSpace
// everywhere. The tag lives in the proto's @inject_tag. Only exported string fields are handled; a slice
// of strings applies the same rules per element, with unique sorting and deduplicating, and dedupe
// deduplicating while preserving first-seen order; nested messages, slices and arrays recurse, and maps
// recurse into pointer values.
func Normalize(s any) error {
	_, err := NormalizeChanged(s)
	return err
}

// NormalizeChanged 与 Normalize 相同，并报告是否有字段真的被改过
//
// 网关用它决定要不要把请求体重新编码：没改过就保留原始 body，签名、幂等哈希与依赖原始字节的
// 下游逻辑都不受影响；只有确实发生 trim / 去重 / 大小写变化时才回写
//
// [EN] Same as Normalize, reporting whether any field actually changed. The gateway uses it to decide
// whether to re-encode the request body: an unchanged request keeps its original bytes, so signatures,
// idempotency hashes and downstream code that depends on the raw body are unaffected; only an actual
// trim, deduplication or case change rewrites it.
func NormalizeChanged(s any) (bool, error) {
	var visit normalizeVisit
	return normalizeValue(reflect.ValueOf(s), &visit), nil
}

// normalizeVisit 跨递归共享的指针访问记录：前 8 个指针用定长数组（零分配），超出后降级到 map
// [EN] Shared pointer-visit state across recursion: first 8 pointers use a fixed array (zero alloc),
// falling back to a map beyond that
type normalizeVisit struct {
	ptrs     [8]uintptr
	n        int
	overflow map[uintptr]bool
}

// mark 记录并判断指针是否已访问；已访问返回 true
// [EN] Records a pointer and reports whether it had already been visited
func (visit *normalizeVisit) mark(ptr uintptr) bool {
	for i := 0; i < visit.n; i++ {
		if visit.ptrs[i] == ptr {
			return true
		}
	}
	if visit.overflow != nil {
		if visit.overflow[ptr] {
			return true
		}
		visit.overflow[ptr] = true
		return false
	}
	if visit.n < len(visit.ptrs) {
		visit.ptrs[visit.n] = ptr
		visit.n++
		return false
	}
	visit.overflow = make(map[uintptr]bool, visit.n+4)
	for i := 0; i < visit.n; i++ {
		visit.overflow[visit.ptrs[i]] = true
	}
	visit.overflow[ptr] = true
	return false
}

// normalizeOp 单条 normalize 动作类型
// [EN] A single normalize operation kind
type normalizeOp uint8

const (
	normalizeOpTrim normalizeOp = iota
	normalizeOpLower
	normalizeOpUpper
	normalizeOpDefault
)

// normalizeStep 有序动作步骤，顺序与标签书写顺序一致
// [EN] Ordered operation step preserving tag declaration order
type normalizeStep struct {
	op  normalizeOp
	arg string
}

// normalizeTagPlan 预解析后的 normalize 标签
// [EN] Pre-parsed normalize tag
type normalizeTagPlan struct {
	steps  []normalizeStep
	unique bool
	dedupe bool
}

// normalizeTagPlanCache tag 字符串 → *normalizeTagPlan
// [EN] Cache from normalize tag string to its parsed plan
var normalizeTagPlanCache sync.Map

// normalizeTagPlanOf 取标签的解析结果，同一标签只解析一次
// [EN] Returns the parsed tag plan, parsing each distinct tag once
func normalizeTagPlanOf(tag string) *normalizeTagPlan {
	if cached, ok := normalizeTagPlanCache.Load(tag); ok {
		return cached.(*normalizeTagPlan)
	}
	plan := &normalizeTagPlan{}
	for _, part := range strings.Split(tag, ",") {
		part = strings.TrimSpace(part)
		switch {
		case part == "trim":
			plan.steps = append(plan.steps, normalizeStep{op: normalizeOpTrim})
		case part == "lower":
			plan.steps = append(plan.steps, normalizeStep{op: normalizeOpLower})
		case part == "upper":
			plan.steps = append(plan.steps, normalizeStep{op: normalizeOpUpper})
		case strings.HasPrefix(part, "default="):
			plan.steps = append(plan.steps, normalizeStep{op: normalizeOpDefault, arg: strings.TrimPrefix(part, "default=")})
		case part == "unique":
			plan.unique = true
		case part == "dedupe":
			plan.dedupe = true
		}
	}
	actual, _ := normalizeTagPlanCache.LoadOrStore(tag, plan)
	return actual.(*normalizeTagPlan)
}

// normalizeFieldPlan 结构体单个字段的整理计划
// [EN] Normalize plan for a single struct field
type normalizeFieldPlan struct {
	tagPlan *normalizeTagPlan
	index   int
	kind    uint8 // 0 其他 / 1 string / 2 []string
	mayNest bool  // 是否需要继续递归子值
}

// normalizeStructPlan 结构体类型的整理计划，避免每次调用重复解析 struct tag
// [EN] Per-type normalize plan avoiding repeated struct tag parsing on every call
type normalizeStructPlan struct {
	fields []normalizeFieldPlan
}

// normalizePlanCache reflect.Type → *normalizeStructPlan
// [EN] Cache from struct type to its normalize plan
var normalizePlanCache sync.Map

// normalizeKindString 与 normalizeKindStringSlice 字段分类常量
// [EN] Field kind constants for normalize plans
const (
	normalizeKindOther       uint8 = 0
	normalizeKindString      uint8 = 1
	normalizeKindStringSlice uint8 = 2
)

// normalizeStructPlanOf 取结构体类型的整理计划，首次调用时编译
// [EN] Returns the normalize plan of a struct type, compiling it on first use
func normalizeStructPlanOf(t reflect.Type) *normalizeStructPlan {
	if cached, ok := normalizePlanCache.Load(t); ok {
		return cached.(*normalizeStructPlan)
	}
	plan := &normalizeStructPlan{fields: make([]normalizeFieldPlan, 0, t.NumField())}
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		// 不可写字段（未导出字段）在整理时应整段跳过，包括其子值
		// [EN] Unexported fields are unsettable and skipped entirely, including their children
		if sf.PkgPath != "" {
			continue
		}
		var tagPlan *normalizeTagPlan
		if tag := sf.Tag.Get("normalize"); tag != "" {
			tagPlan = normalizeTagPlanOf(tag)
		}
		fp := normalizeFieldPlan{
			tagPlan: tagPlan,
			index:   i,
			kind:    normalizeKindOther,
			mayNest: normalizeNeedsRecurse(sf.Type),
		}
		switch {
		case sf.Type.Kind() == reflect.String:
			fp.kind = normalizeKindString
		case sf.Type.Kind() == reflect.Slice && sf.Type.Elem().Kind() == reflect.String:
			fp.kind = normalizeKindStringSlice
		}
		if tagPlan == nil && !fp.mayNest {
			continue
		}
		plan.fields = append(plan.fields, fp)
	}
	actual, _ := normalizePlanCache.LoadOrStore(t, plan)
	return actual.(*normalizeStructPlan)
}

// normalizeNeedsRecurse 判断字段类型是否可能包含需要递归整理的值
//
// 只对指针/结构体/切片/数组/map 递归；纯数值与字符串标量递归本就是空操作
// [EN] Reports whether a field type can contain nested values worth visiting; scalar kinds are no-ops
func normalizeNeedsRecurse(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		return true
	case reflect.Slice, reflect.Array:
		elem := t.Elem()
		for elem.Kind() == reflect.Pointer {
			elem = elem.Elem()
		}
		return elem.Kind() != reflect.String && elem.Kind() != reflect.Uint8
	default:
		return false
	}
}

// normalizeValue 递归整理并报告是否有改动；整理本身不会失败，error 只留在导出签名上
//
// [EN] Normalizes recursively and reports a change; normalizing cannot fail, so only the exported
// signatures keep an error
func normalizeValue(v reflect.Value, visit *normalizeVisit) bool {
	if !v.IsValid() {
		return false
	}
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return false
		}
		if visit.mark(v.Pointer()) {
			return false
		}
		v = v.Elem()
	}
	changed := false
	switch v.Kind() {
	case reflect.Struct:
		// 不可寻址的结构体（如按值传入或 map 值）字段都不可写，原实现会逐个跳过，直接返回等价
		// [EN] Fields of an unaddressable struct are all unsettable; returning early matches the original skips
		if !v.CanAddr() {
			return false
		}
		plan := normalizeStructPlanOf(v.Type())
		for i := range plan.fields {
			fp := &plan.fields[i]
			field := v.Field(fp.index)
			if fp.tagPlan != nil {
				switch fp.kind {
				case normalizeKindString:
					before := field.String()
					if after := applyNormalizeTag(before, fp.tagPlan); after != before {
						field.SetString(after)
						changed = true
					}
				case normalizeKindStringSlice:
					changed = normalizeStringSlice(field, fp.tagPlan) || changed
				}
			}
			if fp.mayNest {
				changed = normalizeValue(field, visit) || changed
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			changed = normalizeValue(v.Index(i), visit) || changed
		}
	case reflect.Map:
		for _, key := range v.MapKeys() {
			changed = normalizeValue(v.MapIndex(key), visit) || changed
		}
	}
	return changed
}

// normalizeStringSlice 按字段标签逐项整理字符串切片：去空、trim，unique 排序去重，dedupe 保序去重
//
// unique 只用于 ID / 编码这类集合字段，顺序没有含义；排序后交给 slices.Compact，避免手写 set
// dedupe 用于需要保留首次出现顺序的 ID 列表，例如批量查询的请求参数
//
// [EN] Applies the field tag to each string element: drops empties, trims, and with unique sorts and
// deduplicates. unique is only for set-shaped fields such as IDs and codes, where order carries no meaning;
// sorting into slices.Compact avoids a hand-written set. dedupe is for ID lists whose first-seen order
// must be preserved, such as batch lookup request parameters.
func normalizeStringSlice(v reflect.Value, plan *normalizeTagPlan) bool {
	n := v.Len()
	if n == 0 {
		return false
	}
	// 小切片先用栈上固定缓冲，避免「本来就无需改动」的调用为比较而分配底层数组
	// [EN] Small slices use a stack buffer so unchanged calls do not allocate just to compare
	var stack [8]string
	var values []string
	if n <= len(stack) {
		values = stack[:0]
	} else {
		values = make([]string, 0, n)
	}
	for i := 0; i < n; i++ {
		if value := applyNormalizeTag(v.Index(i).String(), plan); value != "" {
			values = append(values, value)
		}
	}
	if plan.unique {
		slices.Sort(values)
		values = slices.Compact(values)
	}
	if plan.dedupe {
		values = dedupeStringsInPlace(values)
	}
	if stringSliceEqual(v, values) {
		return false
	}
	out := reflect.MakeSlice(v.Type(), len(values), len(values))
	for i, value := range values {
		out.Index(i).SetString(value)
	}
	v.Set(out)
	return true
}

// dedupeStringsInPlace 保序去重并复用输入切片底层数组，供内部热路径避免额外分配；
// 小切片用嵌套比较（通常无重复、无需建 map），大切片再建 map
// [EN] Deduplicates in first-seen order reusing the input backing array; small slices use a nested
// comparison loop (usually no duplicates, avoiding a map) while large slices use a map
func dedupeStringsInPlace(values []string) []string {
	if len(values) < 2 {
		return values
	}
	if len(values) <= 16 {
		out := values[:1]
		for _, value := range values[1:] {
			dup := false
			for _, seen := range out {
				if seen == value {
					dup = true
					break
				}
			}
			if !dup {
				out = append(out, value)
			}
		}
		return out
	}
	seen := make(map[string]struct{}, len(values))
	out := values[:0]
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

// UniqueStrings 去重并保持首次出现的顺序；空字符串原样保留，由调用方决定是否过滤
//
// [EN] Deduplicates while keeping first-seen order; empty strings are kept for callers to decide
func UniqueStrings(values []string) []string {
	if len(values) < 2 {
		return values
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

// stringSliceEqual 比较反射切片与整理后的字符串切片，长度或任一元素不同即视为有变化
// [EN] Compares the reflected slice with the normalized values; a length or element difference means a change
func stringSliceEqual(v reflect.Value, values []string) bool {
	if v.Len() != len(values) {
		return false
	}
	for i := 0; i < v.Len(); i++ {
		if v.Index(i).String() != values[i] {
			return false
		}
	}
	return true
}

// applyNormalizeTag 按预解析步骤顺序整理单个字符串
// [EN] Applies pre-parsed normalize steps to a single string in order
func applyNormalizeTag(value string, plan *normalizeTagPlan) string {
	for i := range plan.steps {
		step := &plan.steps[i]
		switch step.op {
		case normalizeOpTrim:
			value = strings.TrimSpace(value)
		case normalizeOpLower:
			value = strings.ToLower(value)
		case normalizeOpUpper:
			value = strings.ToUpper(value)
		case normalizeOpDefault:
			if value == "" {
				value = step.arg
			}
		}
	}
	return value
}
