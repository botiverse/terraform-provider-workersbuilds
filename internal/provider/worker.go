// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func workerDataSource() *schema.Resource {
	return &schema.Resource{
		Schema: map[string]*schema.Schema{
			"account_id": {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringMatch(tag, "expected a 32-character hex ID")},
			"name":       {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringIsNotEmpty},
			"tag":        {Type: schema.TypeString, Computed: true},
		},
		ReadContext: func(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
			var scripts []struct {
				Name string `json:"id"`
				Tag  string `json:"tag"`
			}
			account := d.Get("account_id").(string)
			err := m.(*client).request(ctx, "GET", account+"/workers/scripts", nil, &scripts)
			if err != nil {
				return diag.FromErr(err)
			}
			for _, s := range scripts {
				if s.Name != d.Get("name").(string) {
					continue
				}
				if !tag.MatchString(s.Tag) {
					return diag.Errorf("Worker %q has no valid immutable tag", s.Name)
				}
				if err := d.Set("tag", s.Tag); err != nil {
					return diag.FromErr(err)
				}
				d.SetId(account + "/" + s.Tag)
				return nil
			}
			return diag.Errorf("Worker %q was not found in the account", d.Get("name"))
		},
	}
}
