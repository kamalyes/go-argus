/*
 * @Author: kamalyes 501893067@qq.com
 * @Date: 2026-05-29 00:00:00
 * @LastEditors: kamalyes 501893067@qq.com
 * @LastEditTime: 2026-05-29 00:00:00
 * @FilePath: \go-argus\constants\rule_field.go
 * @Description: 跨字段比较规则名常量
 *
 * Copyright (c) 2026 by kamalyes, All Rights Reserved.
 */

package constants

const (
	RuleEqField     = "eqfield"     // 等于指定字段
	RuleNeField     = "nefield"     // 不等于指定字段
	RuleGTField     = "gtfield"     // 大于指定字段
	RuleGTEField    = "gtefield"    // 大于等于指定字段
	RuleLTField     = "ltfield"     // 小于指定字段
	RuleLTEField    = "ltefield"    // 小于等于指定字段
	RuleAfterField  = "afterfield"  // 时间晚于指定字段
	RuleBeforeField = "beforefield" // 时间早于指定字段

	RuleFieldLen = "fieldlen" // 与指定字段长度比较，参数格式: FieldName 或 op:FieldName（op 可选 eq/ne/gt/gte/lt/lte，默认 eq）

	// RuleMaxOffset 分页深度：当前页码之前已跳过的条数 (page-1)*size 不超过上限 | [EN] Paging depth: (page-1)*size stays within the limit
	// 参数格式: sizeField:limit 或 sizeField:limit:defaultSize，例如 size:20000:20 | [EN] Param: sizeField:limit or sizeField:limit:defaultSize
	RuleMaxOffset = "maxoffset"

	// RuleStructMaxOffset 结构体级分页深度，挂在分页消息本身上，取自身 page 与 size 字段计算 | [EN] Struct-level paging depth, tagged on the paging message itself
	// 参数格式: pageField:sizeField:limit[:defaultSize]，例如 page:size:20000:20 | [EN] Param: pageField:sizeField:limit[:defaultSize]
	RuleStructMaxOffset = "structmaxoffset"

	RuleEqCSField  = "eqcsfield"  // 等于跨结构体字段
	RuleNeCSField  = "necsfield"  // 不等于跨结构体字段
	RuleGTCSField  = "gtcsfield"  // 大于跨结构体字段
	RuleGTECSField = "gtecsfield" // 大于等于跨结构体字段
	RuleLTCSField  = "ltcsfield"  // 小于跨结构体字段
	RuleLTECSField = "ltecsfield" // 小于等于跨结构体字段

	RuleFieldContains = "fieldcontains" // 字段包含指定字段值
	RuleFieldExcludes = "fieldexcludes" // 字段不包含指定字段值
)
