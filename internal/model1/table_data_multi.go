// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package model1

import (
	"context"
	"fmt"

	"github.com/derailed/k9s/internal/client"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// ContextCol is the column holding a row's context in multi-context views.
const ContextCol = "CONTEXT"

// ContextRows tracks the resources listed in a given context.
type ContextRows struct {
	Context string
	Objects []runtime.Object
}

// RenderMulti renders resources of several contexts into one table.
// Row IDs are prefixed with the context so equal paths stay distinct.
func (t *TableData) RenderMulti(_ context.Context, r Renderer, cc []ContextRows) error {
	var rows Rows
	for _, c := range cc {
		rr, err := t.hydrate(r, c.Objects)
		if err != nil {
			return fmt.Errorf("%s: %w", c.Context, err)
		}
		for i := range rr {
			rr[i].ID = client.ContextPath(c.Context, rr[i].ID)
			rr[i].Fields = append(Fields{c.Context}, rr[i].Fields...)
		}
		rows = append(rows, rr...)
	}

	h := r.Header(t.namespace)
	if len(h) > 0 {
		h = append(Header{HeaderColumn{Name: ContextCol}}, h...)
	}
	t.Update(rows)
	t.SetHeader(t.namespace, h)
	if t.HeaderCount() == 0 {
		return fmt.Errorf("no data found for resource %s", t.gvr)
	}

	return nil
}

func (t *TableData) hydrate(r Renderer, oo []runtime.Object) (Rows, error) {
	if len(oo) == 0 {
		return nil, nil
	}
	if r.IsGeneric() {
		table, ok := oo[0].(*metav1.Table)
		if !ok {
			return nil, fmt.Errorf("expecting a meta table but got %T", oo[0])
		}
		rows := make(Rows, len(table.Rows))
		return rows, GenericHydrate(t.namespace, table, rows, r)
	}
	rows := make(Rows, len(oo))

	return rows, Hydrate(t.namespace, oo, rows, r)
}
