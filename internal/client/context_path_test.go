// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package client_test

import (
	"testing"

	"github.com/derailed/k9s/internal/client"
	"github.com/stretchr/testify/assert"
)

func TestSplitContextPath(t *testing.T) {
	ctxs := []string{"prod", "prod:eu", "arn:aws:eks:eu-central-1:123:cluster/blee"}

	uu := map[string]struct {
		path, ctx, p string
		ok           bool
	}{
		"namespaced": {
			path: "prod:default/nginx", ctx: "prod", p: "default/nginx", ok: true,
		},
		"longest-match": {
			path: "prod:eu:default/nginx", ctx: "prod:eu", p: "default/nginx", ok: true,
		},
		"eks-arn": {
			path: "arn:aws:eks:eu-central-1:123:cluster/blee:kube-system/coredns",
			ctx:  "arn:aws:eks:eu-central-1:123:cluster/blee", p: "kube-system/coredns", ok: true,
		},
		"cluster-scoped-colon": {
			path: "prod:system:controller:job", ctx: "prod", p: "system:controller:job", ok: true,
		},
		"unknown": {
			path: "staging:default/nginx", p: "staging:default/nginx",
		},
		"plain": {
			path: "default/nginx", p: "default/nginx",
		},
	}

	for k := range uu {
		u := uu[k]
		t.Run(k, func(t *testing.T) {
			ctx, p, ok := client.SplitContextPath(u.path, ctxs)
			assert.Equal(t, u.ok, ok)
			assert.Equal(t, u.ctx, ctx)
			assert.Equal(t, u.p, p)
		})
	}
}

func TestContextPathRoundTrip(t *testing.T) {
	p := client.ContextPath("prod", "default/nginx")
	assert.Equal(t, "prod:default/nginx", p)

	ctx, path, ok := client.SplitContextPath(p, []string{"prod"})
	assert.True(t, ok)
	assert.Equal(t, "prod", ctx)
	assert.Equal(t, "default/nginx", path)
}
