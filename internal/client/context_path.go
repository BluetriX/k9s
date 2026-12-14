// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package client

import "strings"

// ContextSeparator separates a context name from a resource path in multi-context row IDs.
const ContextSeparator = ":"

// ContextPath prefixes a resource path with its context name.
func ContextPath(ctx, path string) string {
	return ctx + ContextSeparator + path
}

// SplitContextPath extracts the context name from a multi-context path.
// Context names may contain the separator (e.g. EKS ARNs), so only known
// contexts are matched, longest first.
func SplitContextPath(path string, contexts []string) (ctx, p string, ok bool) {
	for _, c := range contexts {
		if len(c) <= len(ctx) {
			continue
		}
		if strings.HasPrefix(path, c+ContextSeparator) {
			ctx = c
		}
	}
	if ctx == "" {
		return "", path, false
	}

	return ctx, strings.TrimPrefix(path, ctx+ContextSeparator), true
}
