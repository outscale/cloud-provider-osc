/*
SPDX-FileCopyrightText: 2025 Outscale SAS <opensource@outscale.com>

SPDX-License-Identifier: BSD-3-Clause
*/
package ccm_test

import (
	"sync"
	"testing"

	"github.com/outscale/cloud-provider-osc/ccm"
	"github.com/outscale/osc-sdk-go/services/osc/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	cloudprovider "k8s.io/cloud-provider"
)

func TestInstanceExists(t *testing.T) {
	t.Run("If the instance exists, return true", func(t *testing.T) {
		c, mock, _ := newAPI(t, self, []string{"foo"})
		expectVMs(mock, sdkSelf, sdkVM)
		p := ccm.NewProviderWith(c, nil, ccm.Options{}, &sync.WaitGroup{})
		exists, err := p.InstanceExists(t.Context(), &v1.Node{ObjectMeta: metav1.ObjectMeta{Name: vmNodeName}})
		require.NoError(t, err)
		assert.True(t, exists)
	})
	t.Run("If the instance does not exists, return false", func(t *testing.T) {
		c, mock, _ := newAPI(t, self, []string{"foo"})
		expectVMs(mock, sdkSelf)
		p := ccm.NewProviderWith(c, nil, ccm.Options{}, &sync.WaitGroup{})
		exists, err := p.InstanceExists(t.Context(), &v1.Node{ObjectMeta: metav1.ObjectMeta{Name: vmNodeName}})
		require.NoError(t, err)
		assert.False(t, exists)
	})
	t.Run("If the instance is terminated, return false", func(t *testing.T) {
		sdkTerminated := sdkVM
		sdkTerminated.State = osc.VmStateTerminated
		sdkTerminated.PrivateDnsName = nil
		c, mock, _ := newAPI(t, self, []string{"foo"})
		expectVMs(mock, sdkSelf, sdkTerminated)
		p := ccm.NewProviderWith(c, nil, ccm.Options{}, &sync.WaitGroup{})
		exists, err := p.InstanceExists(t.Context(), &v1.Node{ObjectMeta: metav1.ObjectMeta{Name: vmNodeName}})
		require.NoError(t, err)
		assert.False(t, exists)
	})
}

func TestInstanceShutdown(t *testing.T) {
	t.Run("If the instance is running, return false", func(t *testing.T) {
		c, mock, _ := newAPI(t, self, []string{"foo"})
		expectVMs(mock, sdkSelf, sdkVM)
		p := ccm.NewProviderWith(c, nil, ccm.Options{}, &sync.WaitGroup{})
		shut, err := p.InstanceShutdown(t.Context(), &v1.Node{ObjectMeta: metav1.ObjectMeta{Name: vmNodeName}})
		require.NoError(t, err)
		assert.False(t, shut)
	})
	t.Run("If the instance is stopped, return true", func(t *testing.T) {
		sdkVM := sdkVM
		sdkVM.State = osc.VmStateStopped
		c, mock, _ := newAPI(t, self, []string{"foo"})
		expectVMs(mock, sdkSelf, sdkVM)
		p := ccm.NewProviderWith(c, nil, ccm.Options{}, &sync.WaitGroup{})
		shut, err := p.InstanceShutdown(t.Context(), &v1.Node{ObjectMeta: metav1.ObjectMeta{Name: vmNodeName}})
		require.NoError(t, err)
		assert.True(t, shut)
	})
	t.Run("If the instance is terminated, return a not found error", func(t *testing.T) {
		sdkTerminated := sdkVM
		sdkTerminated.State = osc.VmStateTerminated
		sdkTerminated.PrivateDnsName = nil
		c, mock, _ := newAPI(t, self, []string{"foo"})
		expectVMs(mock, sdkSelf, sdkTerminated)
		p := ccm.NewProviderWith(c, nil, ccm.Options{}, &sync.WaitGroup{})
		_, err := p.InstanceShutdown(t.Context(), &v1.Node{ObjectMeta: metav1.ObjectMeta{Name: vmNodeName}})
		require.ErrorIs(t, err, cloudprovider.InstanceNotFound)
	})
}

func TestInstanceMetadata(t *testing.T) {
	t.Run("Metadata is returned", func(t *testing.T) {
		c, mock, _ := newAPI(t, self, []string{"foo"})
		expectVMs(mock, sdkSelf, sdkVM)
		p := ccm.NewProviderWith(c, nil, ccm.Options{}, &sync.WaitGroup{})
		meta, err := p.InstanceMetadata(t.Context(), &v1.Node{ObjectMeta: metav1.ObjectMeta{Name: vmNodeName}})
		require.NoError(t, err)
		assert.Equal(t, &cloudprovider.InstanceMetadata{
			ProviderID:   "aws:///eu-west-2a/i-foo",
			InstanceType: "tinav3.c1r1p1",
			Zone:         "eu-west-2a",
			Region:       "eu-west-2",
			NodeAddresses: []v1.NodeAddress{
				{Type: v1.NodeInternalIP, Address: "10.0.0.10"},
				{Type: v1.NodeInternalDNS, Address: "10.0.0.10.eu-west-2.compute.internal"},
				{Type: v1.NodeHostName, Address: "10.0.0.10.eu-west-2.compute.internal"},
			},
			AdditionalLabels: map[string]string{
				ccm.NetLabel:                   "net-foo",
				ccm.RoleLabelPrefix + "worker": "",
			},
		}, meta)
	})
	t.Run("Additional labels can be set", func(t *testing.T) {
		c, mock, _ := newAPI(t, self, []string{"foo"})
		sdkLabel := sdkVM
		sdkLabel.Tags = []osc.ResourceTag{{Key: "foo", Value: "foobar"}, {Key: "bar", Value: "barbar"}}
		expectVMs(mock, sdkSelf, sdkLabel)
		p := ccm.NewProviderWith(c, nil, ccm.Options{
			NodeLabels: map[string]string{
				"label.foo":       "foo",
				"label.bar":       "{{ .Tags.bar }}",
				"label.SubRegion": "{{ .SubRegion }}",
			},
		}, &sync.WaitGroup{})
		meta, err := p.InstanceMetadata(t.Context(), &v1.Node{ObjectMeta: metav1.ObjectMeta{Name: vmNodeName}})
		require.NoError(t, err)
		assert.Equal(t, map[string]string{
			"label.foo":       "foo",
			"label.bar":       "barbar",
			"label.SubRegion": "eu-west-2a",
			ccm.NetLabel:      "net-foo",
		}, meta.AdditionalLabels)
	})
	t.Run("If the instance is terminated, return a not found error", func(t *testing.T) {
		sdkTerminated := sdkVM
		sdkTerminated.State = osc.VmStateTerminated
		sdkTerminated.PrivateDnsName = nil
		c, mock, _ := newAPI(t, self, []string{"foo"})
		expectVMs(mock, sdkSelf, sdkTerminated)
		p := ccm.NewProviderWith(c, nil, ccm.Options{}, &sync.WaitGroup{})
		_, err := p.InstanceMetadata(t.Context(), &v1.Node{ObjectMeta: metav1.ObjectMeta{Name: vmNodeName}})
		require.ErrorIs(t, err, cloudprovider.InstanceNotFound)
	})
}
