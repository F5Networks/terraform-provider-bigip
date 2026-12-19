/*
Original work from https://github.com/DealerDotCom/terraform-provider-bigip
Modifications Copyright 2019 F5 Networks Inc.
This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0.
If a copy of the MPL was not distributed with this file,You can obtain one at https://mozilla.org/MPL/2.0/.
*/
package bigip

import (
	"context"
	"fmt"
	"log"
	"path"

	bigip "github.com/f5devcentral/go-bigip"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceBigipNetRouteDomain() *schema.Resource {

	return &schema.Resource{
		CreateContext: resourceBigipNetRouteDomainCreate,
		ReadContext:   resourceBigipNetRouteDomainRead,
		UpdateContext: resourceBigipNetRouteDomainUpdate,
		DeleteContext: resourceBigipNetRouteDomainDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: map[string]*schema.Schema{
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				DiffSuppressFunc: routeDomainNameDiffSuppress,
				Description:      "Name of the route domain, optionally as a full path (e.g. /Common/rd1)",
			},

			"route_domain_id": {
				Type:         schema.TypeInt,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.IntBetween(0, 65534),
				Description:  "Unique numeric ID of the route domain (0–65534)",
			},

			"strict": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Enables or disables strict isolation for the route domain",
			},

			"vlans": {
				Type:        schema.TypeList,
				Optional:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "VLANs that are members of the route domain, as full paths (e.g. /Common/vlan1)",
			},
		},
	}
}

// routeDomainNameDiffSuppress treats "rd1" and "/Common/rd1" as the same route domain.
func routeDomainNameDiffSuppress(_, oldValue, newValue string, _ *schema.ResourceData) bool {
	return path.Base(oldValue) == path.Base(newValue)
}

// routeDomainPayload is the PUT/POST body for a route domain. Unlike
// bigip.RouteDomain, its fields carry no omitempty, so route_domain_id = 0
// and an explicitly empty vlans list are sent to BIG-IP instead of being
// silently dropped. Dropping vlans on Update would leave previously attached
// VLANs in place.
type routeDomainPayload struct {
	Name   string   `json:"name"`
	ID     int      `json:"id"`
	Strict string   `json:"strict"`
	Vlans  []string `json:"vlans"`
}

func resourceBigipNetRouteDomainCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*bigip.BigIP)

	name := path.Base(d.Get("name").(string))
	id := d.Get("route_domain_id").(int)

	log.Printf("[INFO] Creating route domain %s", name)

	vlans := make([]string, 0)
	for _, v := range d.Get("vlans").([]interface{}) {
		vlans = append(vlans, v.(string))
	}

	strict := "disabled"
	if d.Get("strict").(bool) {
		strict = "enabled"
	}

	payload := routeDomainPayload{Name: name, ID: id, Strict: strict, Vlans: vlans}
	if err := restPost(client, "net/route-domain", payload); err != nil {
		return diag.FromErr(fmt.Errorf("error creating route domain %s: %v", name, err))
	}

	d.SetId(name)

	return resourceBigipNetRouteDomainRead(ctx, d, meta)
}

func resourceBigipNetRouteDomainRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*bigip.BigIP)

	name := path.Base(d.Id())

	log.Printf("[INFO] Reading route domain %s", name)

	routeDomains, err := client.RouteDomains()
	if err != nil {
		return diag.FromErr(fmt.Errorf("error retrieving route domains: %v", err))
	}

	var rd *bigip.RouteDomain
	for i := range routeDomains.RouteDomains {
		if routeDomains.RouteDomains[i].Name == path.Base(name) {
			rd = &routeDomains.RouteDomains[i]
			break
		}
	}
	if rd == nil {
		log.Printf("[DEBUG] Route domain %s not found, removing from state", name)
		d.SetId("")
		return nil
	}

	_ = d.Set("name", rd.Name)
	_ = d.Set("route_domain_id", rd.ID)
	_ = d.Set("strict", rd.Strict == "enabled")
	if err := d.Set("vlans", rd.Vlans); err != nil {
		return diag.FromErr(fmt.Errorf("error updating vlans in state for route domain %s: %v", name, err))
	}

	return nil
}

func resourceBigipNetRouteDomainUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*bigip.BigIP)

	name := path.Base(d.Id())

	log.Printf("[INFO] Updating route domain %s", name)

	strict := "disabled"
	if d.Get("strict").(bool) {
		strict = "enabled"
	}

	vlans := make([]string, 0)
	for _, v := range d.Get("vlans").([]interface{}) {
		vlans = append(vlans, v.(string))
	}

	payload := routeDomainPayload{
		Name:   name,
		ID:     d.Get("route_domain_id").(int),
		Strict: strict,
		Vlans:  vlans,
	}
	if err := restPut(client, "net/route-domain/"+name, payload); err != nil {
		return diag.FromErr(fmt.Errorf("error modifying route domain %s: %v", name, err))
	}

	return resourceBigipNetRouteDomainRead(ctx, d, meta)
}

func resourceBigipNetRouteDomainDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*bigip.BigIP)

	name := path.Base(d.Id())

	log.Printf("[INFO] Deleting route domain %s", name)

	if err := client.DeleteRouteDomain(name); err != nil {
		return diag.FromErr(fmt.Errorf("error deleting route domain %s: %v", name, err))
	}
	d.SetId("")
	return nil
}
