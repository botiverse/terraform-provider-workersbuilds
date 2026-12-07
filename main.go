// SPDX-License-Identifier: MPL-2.0

package main

import (
	"github.com/botiverse/terraform-provider-workersbuilds/internal/provider"
	"github.com/hashicorp/terraform-plugin-sdk/v2/plugin"
)

func main() {
	plugin.Serve(&plugin.ServeOpts{ProviderFunc: provider.New})
}
