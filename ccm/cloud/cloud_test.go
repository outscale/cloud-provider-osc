package cloud_test

import (
	"testing"

	"github.com/outscale/cloud-provider-osc/ccm/cloud"
	"github.com/outscale/goutils/k8s/sdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemoteInit(t *testing.T) {
	c, err := cloud.New(t.Context(), "foo", true, sdk.Options{NoCheckAuth: true})
	require.NoError(t, err)
	assert.True(t, c.HasClusterID())
	assert.Empty(t, c.Self)
}
