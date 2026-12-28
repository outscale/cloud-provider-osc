/*
SPDX-FileCopyrightText: 2025 Outscale SAS <opensource@outscale.com>

SPDX-License-Identifier: BSD-3-Clause
*/
package cloud

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/outscale/cloud-provider-osc/ccm/oapi"
	"github.com/outscale/goutils/k8s/batch"
	"github.com/outscale/goutils/k8s/sdk"
	"github.com/outscale/goutils/k8s/tags"
	"github.com/outscale/goutils/sdk/ptr"
	"github.com/outscale/osc-sdk-go/services/osc/v3"
	"github.com/samber/lo"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clientset "k8s.io/client-go/kubernetes"
	"k8s.io/klog/v2"
)

const DefaultReadInterval = time.Second

type Cloud struct {
	api       oapi.Clienter
	Self      *VM
	clusterID []string

	vmBatcher *batch.BatcherByID[osc.Vm]
}

func New(ctx context.Context, clusterID string, remote bool, opts ...sdk.Options) (*Cloud, error) {
	api, err := oapi.NewClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("init cloud: %w", err)
	}
	interval := DefaultReadInterval
	if len(opts) > 0 && opts[0].ReadInterval > 0 {
		interval = opts[0].ReadInterval
	}
	c := &Cloud{
		api:       api,
		vmBatcher: batch.NewVmBatcherByID(interval, api.OAPI()),
	}
	logger := klog.FromContext(ctx)
	logger.V(5).Info("Starting batcher")
	go c.vmBatcher.Run(ctx)

	if clusterID != "" {
		c.clusterID = []string{clusterID}
	}

	if remote {
		if clusterID == "" {
			return nil, errors.New("OSC_CLUSTER_ID needs to be configured in remote setups")
		}
	} else {
		id, err := api.Metadata().GetInstanceID(ctx)
		if err != nil {
			return nil, fmt.Errorf("get metadata: %w", err)
		}
		self, err := c.GetVMByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("error finding self: %w", err)
		}
		if self.NetID == nil {
			logger.V(1).Info("Running in public cloud... LoadBalancer creation will not be possible")
		}
		c.Self = self
		if clusterID == "" {
			// primary cluster ID (CAPOSC v1)
			c.clusterID = []string{self.ClusterID()}
			if self.SubnetID != nil {
				// alternate cluster ID (CAPOSC v0)
				subs, err := api.OAPI().ReadSubnets(ctx, osc.ReadSubnetsRequest{
					Filters: &osc.FiltersSubnet{SubnetIds: &[]string{*self.SubnetID}},
				})
				if err != nil {
					return nil, fmt.Errorf("error finding self subnets: %w", err)
				}
				if len(ptr.From(subs.Subnets)) == 1 {
					for _, t := range ptr.From(subs.Subnets)[0].Tags {
						if cid, ok := strings.CutPrefix(t.Key, tags.ClusterIDPrefix); ok && !slices.Contains(c.clusterID, cid) {
							c.clusterID = append(c.clusterID, cid)
						}
					}
				}
			}
		}
	}
	if len(c.clusterID) > 0 {
		klog.FromContext(ctx).V(3).Info(fmt.Sprintf("Allowed cluster IDs: %v", c.clusterID))
	}
	return c, nil
}

func NewWith(ctx context.Context, api oapi.Clienter, self *VM, clusterID []string) *Cloud {
	c := &Cloud{
		api:       api,
		Self:      self,
		clusterID: clusterID,
		vmBatcher: batch.NewVmBatcherByID(time.Second, api.OAPI()),
	}
	go c.vmBatcher.Run(ctx)
	return c
}

func (c *Cloud) Initialize(ctx context.Context, kube clientset.Interface) {
	// compute clusterID if not already set
	if len(c.clusterID) > 0 {
		return
	}
	logger := klog.FromContext(ctx)
	logger.V(5).Info("Inferring cluster ID from kube-system ns")
	ns, err := kube.CoreV1().Namespaces().Get(ctx, "kube-system", metav1.GetOptions{})
	if err != nil {
		logger.V(3).Error(err, "Unable to infer cluster ID")
		return
	}
	c.clusterID = []string{string(ns.UID)}
	logger.V(3).Info("Inferred cluster ID: " + string(ns.UID))
}

func (c *Cloud) sameCluster(t []osc.ResourceTag) bool {
	for _, cid := range c.clusterID {
		ok, _ := tags.HasClusterID(t, cid)
		if ok {
			return true
		}
	}
	return false
}

func (c *Cloud) HasClusterID() bool {
	return len(c.clusterID) > 0
}

func (c *Cloud) mainSGTagKey() string {
	if len(c.clusterID) == 0 {
		return ""
	}
	return mainSGTagKey(c.clusterID[0])
}

func (c *Cloud) clusterIDTagKey() string {
	if len(c.clusterID) == 0 {
		return ""
	}
	return tags.ClusterIDKey(c.clusterID[0])
}

func (c *Cloud) clusterIDTagKeys() []string {
	return lo.Map(c.clusterID, func(c string, _ int) string {
		return tags.ClusterIDKey(c)
	})
}
