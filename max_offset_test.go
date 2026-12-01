/*
 * @Author: kamalyes 501893067@qq.com
 * @Date: 2026-12-12 12:00:00
 * @LastEditors: kamalyes 501893067@qq.com
 * @LastEditTime: 2026-12-12 12:00:00
 * @FilePath: \go-argus\max_offset_test.go
 * @Description: maxoffset 分页深度规则用例：乘积上限、默认页大小、参数写错的 fail-closed
 *
 * Copyright (c) 2026 by kamalyes, All Rights Reserved.
 */
package validator

import "testing"

// offsetPaging 分页结构：20000 条偏移上限，调用方没传 size 时按服务端默认的 20 条算
// [EN] A paging struct: a 20000-row offset limit, counting a missing size as the server's default of 20
type offsetPaging struct {
	Page int32 `validate:"omitempty,gte=1,maxoffset=size:20000:20"`
	Size int32 `validate:"omitempty,gte=1,lte=200"`
}

// rawOffset 不带 omitempty 与 gte 的分页结构，用来单独验证规则本身对非正页码的处理
// [EN] A paging struct without omitempty or gte, to check what the rule alone does with a non-positive page
type rawOffset struct {
	Page int32 `validate:"maxoffset=size:100:10"`
	Size int32
}

// brokenOffset 参数缺上限 | [EN] The parameter has no limit
type brokenOffset struct {
	Page int32 `validate:"maxoffset=size"`
}

// namelessOffset 参数缺每页条数字段名 | [EN] The parameter has no page-size field name
type namelessOffset struct {
	Page int32 `validate:"maxoffset=:200"`
}

// unknownFieldOffset 每页条数字段不存在，也没给默认值：按 1 条算，只约束页码本身
// [EN] The page-size field does not exist and no default is given: 1 row applies, bounding the page alone
type unknownFieldOffset struct {
	Page int32 `validate:"maxoffset=nope:200"`
}

// TestMaxOffsetBounds 恰好等于上限通过、越一页不通过；size 缺失或不为正时按默认页大小算
// [EN] Exactly at the limit passes and one page further fails; a missing or non-positive size counts as the default
func TestMaxOffsetBounds(t *testing.T) {
	v := New(WithRequiredStructEnabled())
	for _, c := range []struct {
		name string
		req  offsetPaging
		bad  bool
	}{
		{"first page", offsetPaging{Page: 1, Size: 100}, false},
		{"exactly at the limit", offsetPaging{Page: 201, Size: 100}, false},
		{"one page past the limit", offsetPaging{Page: 202, Size: 100}, true},
		{"no page", offsetPaging{Size: 100}, false},
		{"size omitted, at the default limit", offsetPaging{Page: 1001}, false},
		{"size omitted, past the default limit", offsetPaging{Page: 1002}, true},
		{"non-positive size falls back to the default", offsetPaging{Page: 1002, Size: -1}, true},
	} {
		err := v.Struct(&c.req)
		if c.bad != (err != nil) {
			t.Errorf("%s: err = %v, want a failure = %v", c.name, err, c.bad)
		}
	}
}

// nestedRequest 把分页结构套进请求里：网关校验的是请求，规则的父结构是嵌套的分页消息而不是请求本身
// [EN] Nests the paging struct inside a request: the gateway validates requests, so the rule's parent is the nested
// paging message rather than the request itself
type nestedRequest struct {
	PageRequest *offsetPaging
}

// TestMaxOffsetNested 嵌套结构里的分页字段照样按父结构取 size 校验，不需要调用方手工 dive
// [EN] A paging field nested in a request still resolves size from its own parent, without an explicit dive
func TestMaxOffsetNested(t *testing.T) {
	v := New(WithRequiredStructEnabled())
	if err := v.Struct(&nestedRequest{PageRequest: &offsetPaging{Page: 201, Size: 100}}); err != nil {
		t.Errorf("exactly at the limit passes: %v", err)
	}
	if err := v.Struct(&nestedRequest{PageRequest: &offsetPaging{Page: 202, Size: 100}}); err == nil {
		t.Error("a nested request past the limit must fail")
	}
}

// plainPaging 不带任何分页深度标签的分页结构：业务上限挂在请求的 page_request 字段上，而不是分页消息内部
// [EN] A paging struct without depth tags of its own: the business limit hangs on the request's page_request field
// instead of inside the paging message
type plainPaging struct {
	Page int32
	Size int32
}

// strictRequest 业务接口在 page_request 上声明 10 万条上限，比公共 Paging 的百万红线更严
// [EN] A business endpoint declaring a 100000-row limit on page_request, stricter than the shared Paging backstop
type strictRequest struct {
	PageRequest *plainPaging `validate:"omitnil,structmaxoffset=page:size:100000:20"`
}

// brokenStrictRequest 参数缺上限 | [EN] The parameter has no limit
type brokenStrictRequest struct {
	PageRequest *plainPaging `validate:"omitnil,structmaxoffset=page:size"`
}

// TestStructMaxOffset 挂在请求字段上的结构体级上限：不传分页放行，越限拦下，size 缺失按默认页大小算
// [EN] The struct-level limit tagged on a request field: an absent paging message passes, a deeper one fails, and a
// missing size counts as the default page size
func TestStructMaxOffset(t *testing.T) {
	v := New(WithRequiredStructEnabled())
	for _, c := range []struct {
		name string
		req  strictRequest
		bad  bool
	}{
		{"no paging", strictRequest{}, false},
		{"exactly at the limit", strictRequest{PageRequest: &plainPaging{Page: 1001, Size: 100}}, false},
		{"one page past the limit", strictRequest{PageRequest: &plainPaging{Page: 1002, Size: 100}}, true},
		{"size omitted, still inside the default", strictRequest{PageRequest: &plainPaging{Page: 5001}}, false},
		{"size omitted, past the default", strictRequest{PageRequest: &plainPaging{Page: 5002}}, true},
	} {
		err := v.Struct(&c.req)
		if c.bad != (err != nil) {
			t.Errorf("%s: err = %v, want a failure = %v", c.name, err, c.bad)
		}
	}
	if err := v.Struct(&brokenStrictRequest{PageRequest: &plainPaging{Page: 2, Size: 10}}); err == nil {
		t.Error("a parameter without a limit must fail closed")
	}
}

// TestMaxOffsetEdgeCases 非正页码放行交给别的规则；参数写错按不通过，字段不存在时按 1 条算
// [EN] A non-positive page passes to other rules; malformed parameters fail closed, while an unknown field counts 1 row each
func TestMaxOffsetEdgeCases(t *testing.T) {
	v := New(WithRequiredStructEnabled())

	if err := v.Struct(&rawOffset{Page: 0, Size: 10}); err != nil {
		t.Errorf("a non-positive page must pass, leaving it to gte: %v", err)
	}
	if err := v.Struct(&rawOffset{Page: 11, Size: 10}); err != nil {
		t.Errorf("(11-1)*10 must sit exactly at the limit: %v", err)
	}
	if err := v.Struct(&rawOffset{Page: 12, Size: 10}); err == nil {
		t.Error("(12-1)*10 is past the limit and must fail")
	}
	if err := v.Struct(&brokenOffset{Page: 2}); err == nil {
		t.Error("a parameter without a limit must fail closed")
	}
	if err := v.Struct(&namelessOffset{Page: 2}); err == nil {
		t.Error("a parameter without a page-size field must fail closed")
	}
	if err := v.Struct(&unknownFieldOffset{Page: 200}); err != nil {
		t.Errorf("an unknown size field falls back to 1 row: %v", err)
	}
	if err := v.Struct(&unknownFieldOffset{Page: 201}); err != nil {
		t.Errorf("an unknown size field counts 1 row each, so 201 sits exactly at the limit: %v", err)
	}
	if err := v.Struct(&unknownFieldOffset{Page: 202}); err == nil {
		t.Error("an unknown size field still bounds the page, so 202 must fail")
	}
}
