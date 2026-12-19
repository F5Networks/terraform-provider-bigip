/*
Original work from https://github.com/DealerDotCom/terraform-provider-bigip
Modifications Copyright 2019 F5 Networks Inc.
This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0.
If a copy of the MPL was not distributed with this file,You can obtain one at https://mozilla.org/MPL/2.0/.
*/
package bigip

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const routeDomainCollectionPath = "/mgmt/tm/net/route-domain"

// routeDomainBody is the subset of the route-domain payload the provider sends.
type routeDomainBody struct {
	Name   string   `json:"name"`
	ID     int      `json:"id"`
	Strict string   `json:"strict"`
	Vlans  []string `json:"vlans"`
}

func routeDomainServer(t *testing.T, list string, onWrite func(method string, body routeDomainBody) (int, string)) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(routeDomainCollectionPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprint(w, list)
			return
		}
		var body routeDomainBody
		raw, _ := io.ReadAll(r.Body)
		require.NoError(t, json.Unmarshal(raw, &body))
		status, resp := onWrite(r.Method, body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, resp)
	})
	mux.HandleFunc(routeDomainCollectionPath+"/", func(w http.ResponseWriter, r *http.Request) {
		var body routeDomainBody
		if r.Body != nil {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &body)
		}
		status, resp := onWrite(r.Method, body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, resp)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestUnitNetRouteDomainCreateReadUpdateDelete(t *testing.T) {
	name := "test-rd"
	var created, updated routeDomainBody
	var deleted bool

	list := fmt.Sprintf(`{"items":[{"name":"%s","fullPath":"/Common/%s","id":50,"strict":"enabled","vlans":["/Common/vlan1"]}]}`, name, name)
	server := routeDomainServer(t, list, func(method string, body routeDomainBody) (int, string) {
		switch method {
		case http.MethodPost:
			created = body
			return http.StatusOK, `{}`
		case http.MethodPut:
			updated = body
			return http.StatusOK, `{}`
		case http.MethodDelete:
			deleted = true
			return http.StatusOK, `{}`
		}
		return http.StatusMethodNotAllowed, `{}`
	})

	client := NewUnitTestClient(server.URL)
	r := resourceBigipNetRouteDomain()
	d := NewTestResourceData(t, r, map[string]interface{}{
		"name":            name,
		"route_domain_id": 50,
		"strict":          true,
		"vlans":           []interface{}{"/Common/vlan1", "/Common/vlan2"},
	}, "")
	ctx := context.Background()

	diags := resourceBigipNetRouteDomainCreate(ctx, d, client)
	require.False(t, diags.HasError(), "create: %v", diags)
	assert.Equal(t, name, d.Id())
	assert.Equal(t, name, created.Name)
	assert.Equal(t, 50, created.ID)
	assert.Equal(t, "enabled", created.Strict)
	assert.Equal(t, []string{"/Common/vlan1", "/Common/vlan2"}, created.Vlans)

	diags = resourceBigipNetRouteDomainRead(ctx, d, client)
	require.False(t, diags.HasError(), "read: %v", diags)
	assert.Equal(t, name, d.Get("name"))
	assert.Equal(t, 50, d.Get("route_domain_id"))
	assert.True(t, d.Get("strict").(bool))
	assert.Equal(t, []interface{}{"/Common/vlan1"}, d.Get("vlans"))

	require.NoError(t, d.Set("strict", false))
	require.NoError(t, d.Set("vlans", []interface{}{}))
	diags = resourceBigipNetRouteDomainUpdate(ctx, d, client)
	require.False(t, diags.HasError(), "update: %v", diags)
	assert.Equal(t, "disabled", updated.Strict)
	assert.Empty(t, updated.Vlans)
	assert.Equal(t, 50, updated.ID)

	diags = resourceBigipNetRouteDomainDelete(ctx, d, client)
	require.False(t, diags.HasError(), "delete: %v", diags)
	assert.True(t, deleted)
	assert.Equal(t, "", d.Id())
}

func TestUnitNetRouteDomainCreateStrictDisabledNoVlans(t *testing.T) {
	var created routeDomainBody
	server := routeDomainServer(t, `{"items":[]}`, func(method string, body routeDomainBody) (int, string) {
		created = body
		return http.StatusOK, `{}`
	})

	d := NewTestResourceData(t, resourceBigipNetRouteDomain(), map[string]interface{}{
		"name":            "rd-loose",
		"route_domain_id": 7,
		"strict":          false,
	}, "")

	diags := resourceBigipNetRouteDomainCreate(context.Background(), d, NewUnitTestClient(server.URL))
	require.False(t, diags.HasError(), "create: %v", diags)
	assert.Equal(t, "disabled", created.Strict)
	assert.Empty(t, created.Vlans)
}

func TestUnitNetRouteDomainReadPathQualifiedName(t *testing.T) {
	list := `{"items":[{"name":"rd-a","fullPath":"/Common/rd-a","id":3,"strict":"disabled"},{"name":"rd-b","fullPath":"/Common/rd-b","id":4,"strict":"enabled"}]}`
	server := routeDomainServer(t, list, nil)

	d := NewTestResourceData(t, resourceBigipNetRouteDomain(), map[string]interface{}{
		"name":            "/Common/rd-b",
		"route_domain_id": 4,
	}, "/Common/rd-b")

	diags := resourceBigipNetRouteDomainRead(context.Background(), d, NewUnitTestClient(server.URL))
	require.False(t, diags.HasError(), "read: %v", diags)
	assert.Equal(t, "/Common/rd-b", d.Id())
	assert.Equal(t, "rd-b", d.Get("name"))
	assert.Equal(t, 4, d.Get("route_domain_id"))
	assert.True(t, d.Get("strict").(bool))
}

func TestUnitNetRouteDomainNameDiffSuppress(t *testing.T) {
	assert.True(t, routeDomainNameDiffSuppress("name", "rd1", "/Common/rd1", nil))
	assert.True(t, routeDomainNameDiffSuppress("name", "/Common/rd1", "rd1", nil))
	assert.False(t, routeDomainNameDiffSuppress("name", "rd1", "rd2", nil))
}

func TestUnitNetRouteDomainCreatePathQualifiedName(t *testing.T) {
	var created routeDomainBody
	list := `{"items":[{"name":"rd-path","fullPath":"/Common/rd-path","id":8,"strict":"enabled"}]}`
	server := routeDomainServer(t, list, func(method string, body routeDomainBody) (int, string) {
		created = body
		return http.StatusOK, `{}`
	})

	d := NewTestResourceData(t, resourceBigipNetRouteDomain(), map[string]interface{}{
		"name":            "/Common/rd-path",
		"route_domain_id": 8,
	}, "")

	diags := resourceBigipNetRouteDomainCreate(context.Background(), d, NewUnitTestClient(server.URL))
	require.False(t, diags.HasError(), "create: %v", diags)
	assert.Equal(t, "rd-path", created.Name)
	assert.Equal(t, "rd-path", d.Id())
}

func TestUnitNetRouteDomainReadNotFoundRemovesState(t *testing.T) {
	server := routeDomainServer(t, `{"items":[]}`, nil)

	d := NewTestResourceData(t, resourceBigipNetRouteDomain(), map[string]interface{}{
		"name":            "gone-rd",
		"route_domain_id": 7,
	}, "gone-rd")

	diags := resourceBigipNetRouteDomainRead(context.Background(), d, NewUnitTestClient(server.URL))
	require.False(t, diags.HasError(), "read: %v", diags)
	assert.Equal(t, "", d.Id())
}

func TestUnitNetRouteDomainErrors(t *testing.T) {
	fail := func(method string, body routeDomainBody) (int, string) {
		return http.StatusInternalServerError, `{"code":500,"message":"boom"}`
	}
	raw := map[string]interface{}{"name": "test-rd", "route_domain_id": 50}

	t.Run("create", func(t *testing.T) {
		server := routeDomainServer(t, `{"items":[]}`, fail)
		d := NewTestResourceData(t, resourceBigipNetRouteDomain(), raw, "")
		diags := resourceBigipNetRouteDomainCreate(context.Background(), d, NewUnitTestClient(server.URL))
		assert.True(t, diags.HasError())
	})

	t.Run("read list failure", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(routeDomainCollectionPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = fmt.Fprint(w, `{"code":500,"message":"boom"}`)
		})
		server := httptest.NewServer(mux)
		t.Cleanup(server.Close)
		d := NewTestResourceData(t, resourceBigipNetRouteDomain(), raw, "test-rd")
		diags := resourceBigipNetRouteDomainRead(context.Background(), d, NewUnitTestClient(server.URL))
		assert.True(t, diags.HasError())
		assert.Equal(t, "test-rd", d.Id())
	})

	t.Run("update", func(t *testing.T) {
		server := routeDomainServer(t, `{"items":[]}`, fail)
		d := NewTestResourceData(t, resourceBigipNetRouteDomain(), raw, "test-rd")
		diags := resourceBigipNetRouteDomainUpdate(context.Background(), d, NewUnitTestClient(server.URL))
		assert.True(t, diags.HasError())
	})

	t.Run("delete", func(t *testing.T) {
		server := routeDomainServer(t, `{"items":[]}`, fail)
		d := NewTestResourceData(t, resourceBigipNetRouteDomain(), raw, "test-rd")
		diags := resourceBigipNetRouteDomainDelete(context.Background(), d, NewUnitTestClient(server.URL))
		assert.True(t, diags.HasError())
		assert.Equal(t, "test-rd", d.Id())
	})
}

func TestUnitNetRouteDomainIDValidation(t *testing.T) {
	validate := resourceBigipNetRouteDomain().Schema["route_domain_id"].ValidateFunc

	_, errs := validate(0, "route_domain_id")
	assert.Empty(t, errs, "0 is the default route domain and must be accepted")
	_, errs = validate(65534, "route_domain_id")
	assert.Empty(t, errs, "65534 is the top of the schema range")
	_, errs = validate(65535, "route_domain_id")
	assert.NotEmpty(t, errs, "65535 must be rejected")
	_, errs = validate(-1, "route_domain_id")
	assert.NotEmpty(t, errs, "negative IDs must be rejected")
}

// TestUnitNetRouteDomainRawBodyKeepsEmptyVlansAndZeroID checks the wire body
// itself. An empty vlans list must reach BIG-IP as "vlans":[] so Update
// detaches the last VLAN, and route_domain_id 0 must not be dropped.
func TestUnitNetRouteDomainRawBodyKeepsEmptyVlansAndZeroID(t *testing.T) {
	var rawPut, rawPost []byte
	mux := http.NewServeMux()
	mux.HandleFunc(routeDomainCollectionPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = fmt.Fprint(w, `{"items":[{"name":"rd-zero","id":0,"strict":"enabled"}]}`)
			return
		}
		rawPost, _ = io.ReadAll(r.Body)
		_, _ = fmt.Fprint(w, `{}`)
	})
	mux.HandleFunc(routeDomainCollectionPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = fmt.Fprint(w, `{"name":"rd-zero","id":0,"strict":"enabled"}`)
			return
		}
		rawPut, _ = io.ReadAll(r.Body)
		_, _ = fmt.Fprint(w, `{}`)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	client := NewUnitTestClient(server.URL)

	d := NewTestResourceData(t, resourceBigipNetRouteDomain(), map[string]interface{}{
		"name":            "rd-zero",
		"route_domain_id": 0,
		"strict":          true,
		"vlans":           []interface{}{},
	}, "rd-zero")
	require.False(t, resourceBigipNetRouteDomainUpdate(context.Background(), d, client).HasError())
	assert.JSONEq(t, `{"name":"rd-zero","id":0,"strict":"enabled","vlans":[]}`, string(rawPut))

	d = NewTestResourceData(t, resourceBigipNetRouteDomain(), map[string]interface{}{
		"name":            "rd-zero",
		"route_domain_id": 0,
		"strict":          false,
		"vlans":           []interface{}{},
	}, "")
	require.False(t, resourceBigipNetRouteDomainCreate(context.Background(), d, client).HasError())
	assert.JSONEq(t, `{"name":"rd-zero","id":0,"strict":"disabled","vlans":[]}`, string(rawPost))
}
