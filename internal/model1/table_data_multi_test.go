// SPDX-License-Identifier: Apache-2.0
// Copyright Authors of K9s

package model1_test

import (
	"context"
	"testing"

	"github.com/derailed/k9s/internal/client"
	"github.com/derailed/k9s/internal/config"
	"github.com/derailed/k9s/internal/model1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

func TestTableDataRenderMulti(t *testing.T) {
	td := model1.NewTableData(client.PodGVR)
	td.Reset(client.NamespaceAll)

	cc := []model1.ContextRows{
		{Context: "alpha", Objects: []runtime.Object{newObj("default", "nginx")}},
		{Context: "beta", Objects: []runtime.Object{newObj("default", "nginx"), newObj("team-a", "api")}},
		{Context: "gamma"},
	}
	require.NoError(t, td.RenderMulti(context.Background(), fakeRenderer{}, cc))

	assert.Equal(t, []string{"CONTEXT", "NAMESPACE", "NAME"}, td.ColumnNames(true))
	assert.Equal(t, 3, td.RowCount())
	for id, fields := range map[string]model1.Fields{
		"alpha:default/nginx": {"alpha", "default", "nginx"},
		"beta:default/nginx":  {"beta", "default", "nginx"},
		"beta:team-a/api":     {"beta", "team-a", "api"},
	} {
		re, ok := td.FindRow(id)
		require.True(t, ok, id)
		assert.Equal(t, fields, re.Row.Fields)
	}

	// A second pass without beta drops its rows.
	require.NoError(t, td.RenderMulti(context.Background(), fakeRenderer{}, cc[:1]))
	assert.Equal(t, 1, td.RowCount())
}

func newObj(ns, n string) *unstructured.Unstructured {
	o := unstructured.Unstructured{}
	o.SetNamespace(ns)
	o.SetName(n)

	return &o
}

type fakeRenderer struct{}

func (fakeRenderer) IsGeneric() bool { return false }

func (fakeRenderer) Render(o any, _ string, row *model1.Row) error {
	u := o.(*unstructured.Unstructured)
	row.ID = u.GetNamespace() + "/" + u.GetName()
	row.Fields = model1.Fields{u.GetNamespace(), u.GetName()}

	return nil
}

func (fakeRenderer) Header(string) model1.Header {
	return model1.Header{{Name: "NAMESPACE"}, {Name: "NAME"}}
}

func (fakeRenderer) ColorerFunc() model1.ColorerFunc { return model1.DefaultColorer }

func (fakeRenderer) SetViewSetting(*config.ViewSetting) {}

func (fakeRenderer) Healthy(context.Context, any) error { return nil }
