// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var tag = regexp.MustCompile("^[0-9a-fA-F]{32}$")
var uuid = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func New() *schema.Provider {
	return &schema.Provider{
		ResourcesMap:   map[string]*schema.Resource{"workersbuilds_trigger": triggerResource()},
		DataSourcesMap: map[string]*schema.Resource{"workersbuilds_worker": workerDataSource()},
		ConfigureContextFunc: func(ctx context.Context, d *schema.ResourceData) (any, diag.Diagnostics) {
			token := os.Getenv("CLOUDFLARE_API_TOKEN")
			if token == "" {
				return nil, diag.Errorf("set CLOUDFLARE_API_TOKEN to a user API token with Workers Builds Configuration Edit")
			}
			return newClient(token), nil
		},
	}
}

var repoFields = []string{"provider_account_id", "provider_account_name", "repo_id", "repo_name"}
var settings = []string{"trigger_name", "build_command", "deploy_command", "root_directory", "build_token_uuid", "branch_includes", "branch_excludes", "path_includes", "path_excludes"}

func triggerResource() *schema.Resource {
	fields := map[string]*schema.Schema{}
	for _, k := range []string{"account_id", "worker_tag"} {
		fields[k] = &schema.Schema{Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.StringMatch(tag, "expected a 32-character hex ID")}
	}
	for _, k := range repoFields {
		fields[k] = &schema.Schema{Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.StringIsNotEmpty}
	}
	for _, k := range []string{"trigger_name", "deploy_command", "build_token_uuid"} {
		fields[k] = &schema.Schema{Type: schema.TypeString, Required: true, ValidateFunc: validation.StringIsNotEmpty}
	}
	fields["build_token_uuid"].ValidateFunc = validation.StringMatch(uuid, "expected the build token UUID")
	fields["build_command"] = &schema.Schema{Type: schema.TypeString, Optional: true, Default: ""}
	fields["root_directory"] = &schema.Schema{Type: schema.TypeString, Optional: true, Default: "/", ValidateFunc: validation.StringIsNotEmpty}
	for _, k := range []string{"branch_includes", "branch_excludes", "path_includes", "path_excludes"} {
		fields[k] = &schema.Schema{Type: schema.TypeSet, Optional: true, Elem: &schema.Schema{Type: schema.TypeString, ValidateFunc: validation.StringIsNotEmpty}}
	}
	fields["branch_includes"].Required = true
	fields["branch_includes"].Optional = false
	fields["branch_includes"].MinItems = 1
	return &schema.Resource{Schema: fields, CreateContext: create, ReadContext: read, UpdateContext: update, DeleteContext: remove,
		Importer: &schema.ResourceImporter{StateContext: importTrigger}}
}

func importTrigger(ctx context.Context, d *schema.ResourceData, m any) ([]*schema.ResourceData, error) {
	parts := strings.Split(d.Id(), "/")
	if len(parts) != 3 || !tag.MatchString(parts[0]) || !tag.MatchString(parts[1]) || !uuid.MatchString(parts[2]) {
		return nil, fmt.Errorf("import expects account_id/worker_tag/trigger_uuid")
	}
	if err := d.Set("account_id", parts[0]); err != nil {
		return nil, err
	}
	if err := d.Set("worker_tag", parts[1]); err != nil {
		return nil, err
	}
	d.SetId(parts[2])
	return []*schema.ResourceData{d}, nil
}

func base(d *schema.ResourceData) string { return d.Get("account_id").(string) + "/builds/" }

type trigger struct {
	ID     string         `json:"trigger_uuid"`
	Tag    string         `json:"external_script_id"`
	Repo   map[string]any `json:"repo_connection"`
	Fields map[string]any `json:"-"`
}

func (t *trigger) UnmarshalJSON(b []byte) error {
	type wire trigger
	if err := json.Unmarshal(b, (*wire)(t)); err != nil {
		return err
	}
	return json.Unmarshal(b, &t.Fields)
}

func list(ctx context.Context, c *client, d *schema.ResourceData) ([]trigger, error) {
	var rows []trigger
	err := c.request(ctx, "GET", base(d)+"workers/"+d.Get("worker_tag").(string)+"/triggers", nil, &rows)
	for _, r := range rows {
		if !uuid.MatchString(r.ID) || r.Tag != d.Get("worker_tag").(string) {
			return nil, fmt.Errorf("unexpected trigger identity in Cloudflare response")
		}
	}
	return rows, err
}

func payload(d *schema.ResourceData, changedOnly bool) map[string]any {
	body := map[string]any{}
	for _, k := range settings {
		if changedOnly && !d.HasChange(k) {
			continue
		}
		v := d.Get(k)
		if set, ok := v.(*schema.Set); ok {
			v = set.List()
		}
		body[k] = v
	}
	return body
}

func create(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*client)
	c.createMu.Lock()
	defer c.createMu.Unlock()
	rows, err := list(ctx, c, d)
	if err != nil {
		return diag.FromErr(err)
	}
	if len(rows) > 0 {
		return diag.Errorf("Worker already has a build trigger. Import its account_id/worker_tag/trigger_uuid before managing it")
	}
	repo := map[string]any{"provider_type": "github"}
	for _, k := range repoFields {
		repo[k] = d.Get(k)
	}
	var conn struct {
		ID string `json:"repo_connection_uuid"`
	}
	if err := c.request(ctx, "PUT", base(d)+"repos/connections", repo, &conn); err != nil {
		return diag.FromErr(err)
	}
	if !uuid.MatchString(conn.ID) {
		return diag.Errorf("Cloudflare returned an invalid repository connection UUID")
	}
	body := payload(d, false)
	body["repo_connection_uuid"] = conn.ID
	body["external_script_id"] = d.Get("worker_tag")
	var created trigger
	if err := c.request(ctx, "POST", base(d)+"triggers", body, &created); err != nil {
		return diag.FromErr(err)
	}
	if !uuid.MatchString(created.ID) {
		return diag.Errorf("Cloudflare returned an invalid trigger UUID; inspect existing triggers before retrying")
	}
	d.SetId(created.ID)
	return refresh(ctx, d, c, true)
}

func refresh(ctx context.Context, d *schema.ResourceData, c *client, expectPresent bool) diag.Diagnostics {
	rows, err := list(ctx, c, d)
	if err != nil {
		return diag.FromErr(err)
	}
	for _, r := range rows {
		if r.ID != d.Id() {
			continue
		}
		if r.Repo["provider_type"] != "github" {
			return diag.Errorf("trigger is not connected to GitHub")
		}
		for _, k := range repoFields {
			v, ok := r.Repo[k].(string)
			if !ok || v == "" {
				return diag.Errorf("Cloudflare omitted repository field %s", k)
			}
			if err := d.Set(k, v); err != nil {
				return diag.FromErr(err)
			}
		}
		for _, k := range settings {
			v, ok := r.Fields[k]
			if !ok {
				return diag.Errorf("Cloudflare omitted trigger setting %s", k)
			}
			if err := d.Set(k, v); err != nil {
				return diag.FromErr(err)
			}
		}
		return nil
	}
	if expectPresent {
		return diag.Errorf("created or updated trigger %s has not appeared in the Worker readback", d.Id())
	}
	d.SetId("")
	return nil
}

func read(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	return refresh(ctx, d, m.(*client), false)
}
func update(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*client)
	err := c.request(ctx, "PATCH", base(d)+"triggers/"+d.Id(), payload(d, true), nil)
	if err != nil {
		return diag.FromErr(err)
	}
	return refresh(ctx, d, c, true)
}
func remove(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*client)
	rows, err := list(ctx, c, d)
	if err != nil {
		return diag.FromErr(err)
	}
	for _, r := range rows {
		if r.ID != d.Id() {
			continue
		}
		if err := c.request(ctx, "DELETE", base(d)+"triggers/"+d.Id(), nil, nil); err != nil {
			return diag.FromErr(err)
		}
		after, err := list(ctx, c, d)
		if err != nil {
			return diag.FromErr(err)
		}
		for _, row := range after {
			if row.ID == d.Id() {
				return diag.Errorf("trigger is still present after DELETE")
			}
		}
		break
	}
	d.SetId("")
	return nil
}
