// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const accountID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const workerTag = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
const triggerID = "00000000-0000-4000-8000-000000000001"
const connectionID = "00000000-0000-4000-8000-000000000002"

func testConfig(branch string) string {
	return fmt.Sprintf(`data "workersbuilds_worker" "target" {
 account_id = "%s"
 name = "example-staging"
}
resource "workersbuilds_trigger" "test" {
 account_id = "%s"
 worker_tag = data.workersbuilds_worker.target.tag
 repo_id = "42"
 repo_name = "example"
 provider_account_id = "7"
 provider_account_name = "example-org"
 trigger_name = "push"
 branch_includes = [%q]
 deploy_command = "npx wrangler deploy"
 build_token_uuid = "00000000-0000-4000-8000-000000000003"
}`, accountID, accountID, branch)
}

func TestSchema(t *testing.T) {
	if err := New().InternalValidate(); err != nil {
		t.Fatal(err)
	}
}

// Exercise Terraform's plan, apply, refresh, import and destroy against the
// HTTP contract. No credentials or Cloudflare resources are needed.
func TestLifecycle(t *testing.T) {
	tf, err := exec.LookPath("terraform")
	if err != nil {
		t.Skip("terraform executable required for lifecycle test")
	}
	t.Setenv("TF_ACC_TERRAFORM_PATH", tf)
	var mu sync.Mutex
	var row, repo map[string]any
	var posts, patches, deletes int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer example" {
			t.Error("wrong authorization")
			w.WriteHeader(403)
			return
		}
		prefix := "/" + accountID + "/builds/"
		var result any
		switch r.Method + " " + strings.TrimPrefix(r.URL.Path, prefix) {
		case "GET /" + accountID + "/workers/scripts":
			result = []map[string]string{{"id": "example-staging", "tag": workerTag}}
		case "GET workers/" + workerTag + "/triggers":
			rows := []map[string]any{}
			if row != nil {
				rows = append(rows, row)
			}
			result = rows
		case "PUT repos/connections":
			if err := json.NewDecoder(r.Body).Decode(&repo); err != nil {
				t.Error(err)
			}
			if repo["repo_id"] != "42" || repo["provider_type"] != "github" {
				t.Errorf("invalid repo %v", repo)
			}
			result = map[string]any{"repo_connection_uuid": connectionID}
		case "POST triggers":
			posts++
			if row != nil {
				t.Error("duplicate create")
				w.WriteHeader(409)
				return
			}
			if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
				t.Error(err)
			}
			if row["repo_connection_uuid"] != connectionID || row["external_script_id"] != workerTag {
				t.Error("wrong connection or worker")
			}
			for _, key := range []string{"branch_excludes", "path_includes", "path_excludes"} {
				if _, ok := row[key].([]any); !ok {
					t.Errorf("%s must be an array", key)
				}
			}
			row["repo_connection"] = repo
			row["trigger_uuid"] = triggerID
			result = row
		case "PATCH triggers/" + triggerID:
			patches++
			var patch map[string]any
			if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
				t.Error(err)
			}
			if len(patch) != 1 {
				t.Errorf("PATCH changed unrelated settings: %v", patch)
			}
			for k, v := range patch {
				row[k] = v
			}
			result = row
		case "DELETE triggers/" + triggerID:
			deletes++
			row = nil
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"success": true, "result": result})
	}))
	defer server.Close()
	factory := func() (*schema.Provider, error) {
		p := New()
		c := newClient("example")
		c.base = server.URL + "/"
		p.ConfigureContextFunc = func(context.Context, *schema.ResourceData) (any, diag.Diagnostics) { return c, nil }
		return p, nil
	}
	resource.UnitTest(t, resource.TestCase{ProviderFactories: map[string]func() (*schema.Provider, error){"workersbuilds": factory},
		Steps: []resource.TestStep{
			{Config: testConfig("staging")},
			{Config: testConfig("staging"), PlanOnly: true},
			{Config: testConfig("main")},
			{ResourceName: "workersbuilds_trigger.test", ImportState: true, ImportStateVerify: true, ImportStateId: accountID + "/" + workerTag + "/" + triggerID},
			{PreConfig: func() { mu.Lock(); defer mu.Unlock(); row["trigger_name"] = "drift" }, Config: testConfig("main")},
		}, CheckDestroy: func(s *terraform.State) error {
			mu.Lock()
			defer mu.Unlock()
			if row != nil || posts != 1 || patches != 2 || deletes != 1 {
				return fmt.Errorf("unexpected lifecycle: create %d, update %d, delete %d", posts, patches, deletes)
			}
			return nil
		}})
}

func TestCreateRefusesExisting(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("unexpected write %s", r.Method)
		}
		fmt.Fprintf(w, `{"success":true,"result":[{"external_script_id":%q,"trigger_uuid":%q}]}`, workerTag, triggerID)
	}))
	defer s.Close()
	c := newClient("x")
	c.base = s.URL + "/"
	d := schema.TestResourceDataRaw(t, triggerResource().Schema, map[string]any{"worker_tag": workerTag, "account_id": accountID})
	if diags := create(context.Background(), d, c); !diags.HasError() {
		t.Fatal("expected import requirement")
	}
}
