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
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"

	bigip "github.com/f5devcentral/go-bigip"
	"github.com/f5devcentral/go-bigip/f5teem"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var CONTROLS = schema.NewSet(schema.HashString, []interface{}{"caching", "compression", "classification", "forwarding", "request-adaptation", "response-adaptation", "server-ssl"})
var REQUIRES = schema.NewSet(schema.HashString, []interface{}{"client-ssl", "ssl-persistence", "tcp", "http"})

func resourceBigipLtmPolicy() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceBigipLtmPolicyCreate,
		ReadContext:   resourceBigipLtmPolicyRead,
		UpdateContext: resourceBigipLtmPolicyUpdate,
		DeleteContext: resourceBigipLtmPolicyDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: map[string]*schema.Schema{
			"name": {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "Name of the Policy",
				ForceNew:     true,
				ValidateFunc: validateF5NameWithDirectory,
			},
			"description": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Specifies descriptive text that identifies the ltm policy.",
			},
			"published_copy": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Publish the Policy",
				ForceNew:    true,
				Deprecated:  "This attribute is not required anymore because the resource automatically publishes the policy, for that reason this field is deprecated and will be removed in a future release.",
			},
			"controls": {
				Type:     schema.TypeSet,
				Set:      schema.HashString,
				Elem:     &schema.Schema{Type: schema.TypeString},
				Optional: true,
			},
			"requires": {
				Type:     schema.TypeSet,
				Set:      schema.HashString,
				Elem:     &schema.Schema{Type: schema.TypeString},
				Optional: true,
			},
			"strategy": {
				Type:     schema.TypeString,
				Optional: true,
				Default:  "/Common/first-match",
				DiffSuppressFunc: func(k, old, new string, d *schema.ResourceData) bool {
					oldSlice := strings.Split(old, "/")
					newSlice := strings.Split(new, "/")
					return oldSlice[len(oldSlice)-1] == newSlice[len(newSlice)-1]
				},
				ValidateFunc: validation.StringInSlice([]string{"/Common/first-match", "/Common/all-match",
					"/Common/best-match", "first-match", "all-match", "best-match"}, false),
				Description: "Policy Strategy (i.e. /Common/first-match)",
			},
			"rule": {
				Type:     schema.TypeList,
				Optional: true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"name": {
							Type:        schema.TypeString,
							Required:    true,
							Description: "Rule name",
						},
						"description": {
							Type:        schema.TypeString,
							Optional:    true,
							Description: "Specifies descriptive text that identifies the irule attached to policy.",
						},
						"action": {
							Type:     schema.TypeList,
							Optional: true,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"app_service": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"application": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"asm": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"avr": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"cache": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"carp": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"category": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"classify": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"clone_pool": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"code": {
										Type:     schema.TypeInt,
										Optional: true,
										Computed: true,
									},
									"compress": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"content": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"connection": {
										Type:     schema.TypeBool,
										Optional: true,
										// Computed: true,
										Default: true,
										DiffSuppressFunc: func(k, old, new string, d *schema.ResourceData) bool {
											if old == "false" && new == "true" {
												flowKey := strings.TrimSuffix(k, "connection") + "flow"
												if v, ok := d.GetOk(flowKey); ok && v.(bool) {
													return true
												}
											}
											return false
										},
									},
									"cookie_hash": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"cookie_insert": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"cookie_passive": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"cookie_rewrite": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"decompress": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"defer": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"destination_address": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"domain": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"enable": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"disable": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"expiry": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"expiry_secs": {
										Type:     schema.TypeInt,
										Optional: true,
										Computed: true,
									},
									"expression": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"extension": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"facility": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"flow": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"forward": {
										Type:     schema.TypeBool,
										Optional: true,
										//Computed: true,
										Default: false,
									},
									"from_profile": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"hash": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"host": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"http": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_basic_auth": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_cookie": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_header": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_host": {
										Type:     schema.TypeBool,
										Optional: true,
										//Computed: true,
									},
									"http_referer": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_reply": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_set_cookie": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_uri": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"ifile": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"insert": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"internal_virtual": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"ip_address": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"key": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"l7dos": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"length": {
										Type:     schema.TypeInt,
										Optional: true,
										Computed: true,
									},
									"location": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"log": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"ltm_policy": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"member": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"message": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"tm_name": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"netmask": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"nexthop": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"node": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"offset": {
										Type:     schema.TypeInt,
										Optional: true,
										Computed: true,
									},
									"path": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"pem": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"persist": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"pin": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"policy": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"pool": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"port": {
										Type:     schema.TypeInt,
										Optional: true,
										Computed: true,
									},
									"priority": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"profile": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"protocol": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"query_string": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"rateclass": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"redirect": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"remove": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"replace": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"request": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"request_adapt": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"reset": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"response": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"response_adapt": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"scheme": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"script": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"select": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"server_ssl": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"set_variable": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"shutdown": {
										Type:     schema.TypeBool,
										Optional: true,
										// Computed: true,
										// Default: false,
									},
									"snat": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"snatpool": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"source_address": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"ssl_client_hello": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"ssl_server_handshake": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"ssl_server_hello": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"ssl_session_id": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"status": {
										Type:     schema.TypeInt,
										Optional: true,
										Computed: true,
									},
									"tcl": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"tcp_nagle": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"text": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"timeout": {
										Type:     schema.TypeInt,
										Optional: true,
										Computed: true,
									},
									"uie": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"universal": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"value": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"virtual": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"vlan": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"vlan_id": {
										Type:     schema.TypeInt,
										Optional: true,
										Computed: true,
									},
									"wam": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"write": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
								},
							},
						},
						"condition": {
							Type:     schema.TypeList,
							Optional: true,
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"address": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"all": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"app_service": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"browser_type": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"browser_version": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"case_insensitive": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"case_sensitive": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"cipher": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"cipher_bits": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"client_ssl": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"code": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"common_name": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"contains": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"continent": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"country_code": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"country_name": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"cpu_usage": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"datagroup": {
										Type:     schema.TypeString,
										Optional: true,
										//Computed: true,
									},
									"device_make": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"device_model": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"domain": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"ends_with": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"equals": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"expiry": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"extension": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"external": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"geoip": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"greater": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"greater_or_equal": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"host": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_basic_auth": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_cookie": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_header": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_host": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_method": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_referer": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_set_cookie": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_status": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_uri": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_user_agent": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"http_version": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"index": {
										Type:     schema.TypeInt,
										Optional: true,
										Computed: true,
									},
									"internal": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"isp": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"last_15secs": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"last_1min": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"last_5mins": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"less": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"less_or_equal": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"local": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"major": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"matches": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"minor": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"missing": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"mss": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"tm_name": {
										Type:     schema.TypeString,
										Optional: true,
										Computed: true,
									},
									"not": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"exists": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"org": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"password": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"path": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"path_segment": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"port": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"present": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"protocol": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"query_parameter": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"query_string": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"region_code": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"region_name": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"remote": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"request": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"client_accepted": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"response": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"route_domain": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"rtt": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"scheme": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"server_name": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"ssl_cert": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"ssl_client_hello": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"ssl_extension": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"ssl_server_handshake": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"ssl_server_hello": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"starts_with": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"tcp": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"text": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"unnamed_query_parameter": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"user_agent_token": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"username": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"value": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"values": {
										Type:     schema.TypeList,
										Optional: true,
										Computed: true,
										Elem:     &schema.Schema{Type: schema.TypeString},
									},
									"version": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"vlan": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
									"vlan_id": {
										Type:     schema.TypeBool,
										Optional: true,
										Computed: true,
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func resourceBigipLtmPolicyCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*bigip.BigIP)
	name := d.Get("name").(string)
	polStr := strings.Split(name, "/")
	re := regexp.MustCompile("/([a-zA-z0-9? ,_-]+)/([a-zA-z0-9? ,._-]+)")
	match := re.FindStringSubmatch(name)
	if match == nil {
		return diag.FromErr(fmt.Errorf("Policy name failed to match the regex, and should be of format /partition/policy_name "))
	}
	partition := strings.Join(polStr[:len(polStr)-1], "/")
	policyName := polStr[len(polStr)-1]

	log.Printf("[INFO] Creating Policy : %+v in partion : %+v", policyName, partition)

	p := dataToPolicy(name, d)

	err := client.CreatePolicy(&p)
	if err != nil {
		return diag.FromErr(err)
	}
	publishedCopy := d.Get("published_copy").(string)
	if publishedCopy == "" {
		publishedCopy = partition + "/Drafts/" + policyName
	} else {
		publishedCopy = partition + "/" + publishedCopy
	}
	t := client.PublishPolicy(policyName, publishedCopy)
	if t != nil {
		return diag.FromErr(t)
	}
	d.SetId(name)
	if !client.Teem {
		id := uuid.New()
		uniqueID := id.String()
		assetInfo := f5teem.AssetInfo{
			Name:    "Terraform-provider-bigip",
			Version: client.UserAgent,
			Id:      uniqueID,
		}
		apiKey := os.Getenv("TEEM_API_KEY")
		teemDevice := f5teem.AnonymousClient(assetInfo, apiKey)
		f := map[string]interface{}{
			"Terraform Version": client.UserAgent,
		}
		tsVer := strings.Split(client.UserAgent, "/")
		err = teemDevice.Report(f, "bigip_ltm_policy", tsVer[3])
		if err != nil {
			log.Printf("[ERROR]Sending Telemetry data failed:%v", err)
		}
	}
	return resourceBigipLtmPolicyRead(ctx, d, meta)
}

func resourceBigipLtmPolicyRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*bigip.BigIP)
	name := d.Id()
	polStr := strings.Split(name, "/")
	re := regexp.MustCompile("/([a-zA-z0-9? ,_-]+)/([a-zA-z0-9? ,._-]+)")
	match := re.FindStringSubmatch(name)
	if match == nil {
		return diag.FromErr(fmt.Errorf("policy name failed to match the regex, and should be of format /partition/policy_name"))
	}
	partition := strings.Join(polStr[:len(polStr)-1], "~")
	policyName := polStr[len(polStr)-1]

	log.Println("[INFO] Fetching policy " + policyName)
	p, err := client.GetPolicy(policyName, partition)

	if err != nil {
		log.Printf("[ERROR] Unable to Retrieve Policy   (%s) (%v) ", policyName, err)
		return diag.FromErr(err)
	}

	if p == nil {
		log.Printf("[WARN] Policy  (%s) not found, removing from state", d.Id())
		d.SetId("")
		return nil
	}

	return policyToData(p, d)
}

func resourceBigipLtmPolicyUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*bigip.BigIP)
	name := d.Id()
	polStr := strings.Split(name, "/")
	re := regexp.MustCompile("/([a-zA-z0-9? ,_-]+)/([a-zA-z0-9? ,._-]+)")
	match := re.FindStringSubmatch(name)
	if match == nil {
		return diag.FromErr(fmt.Errorf("policy name failed to match the regex, and should be of format /partition/policy_name"))
	}
	partition := strings.Join(polStr[:len(polStr)-1], "/")
	partition2 := strings.Join(polStr[:len(polStr)-1], "~")
	policyName := polStr[len(polStr)-1]

	log.Println("[INFO] Updating  Policy " + policyName)

	p := dataToPolicy(name, d)
	ok, _ := client.CheckDraftPolicy(policyName, partition2)
	if !ok {
		err := client.CreatePolicyDraft(policyName, partition2)
		if err != nil {
			log.Printf("[ERROR] Unable to Create Draft Policy   (%s) (%v) ", policyName, err)
			return diag.FromErr(err)
		}
	}
	err := client.UpdatePolicy(policyName, partition2, &p)
	if err != nil {
		log.Printf("[ERROR] Unable to Update Draft Policy   (%s) (%v) ", policyName, err)
		return diag.FromErr(err)
	}
	publishedCopy := d.Get("published_copy").(string)
	if publishedCopy == "" {
		publishedCopy = partition + "/Drafts/" + policyName
	} else {
		publishedCopy = partition + "/" + publishedCopy
	}
	err = client.PublishPolicy(policyName, publishedCopy)
	if err != nil {
		log.Printf("[ERROR] Unable to Publish Policy   (%s) (%v) ", policyName, err)
		return diag.FromErr(err)
	}
	return resourceBigipLtmPolicyRead(ctx, d, meta)
}

func resourceBigipLtmPolicyDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	client := meta.(*bigip.BigIP)
	name := d.Id()
	polStr := strings.Split(name, "/")

	re := regexp.MustCompile("/([a-zA-z0-9? ,_-]+)/([a-zA-z0-9? ,._-]+)")
	match := re.FindStringSubmatch(name)
	if match == nil {
		return diag.FromErr(fmt.Errorf("policy name failed to match the regex, and should be of format /partition/policy_name"))
	}
	partition := strings.Join(polStr[:len(polStr)-1], "/")
	policyName := polStr[len(polStr)-1]

	err := client.DeletePolicy(policyName, partition)
	if err != nil {
		log.Printf("[ERROR] Unable to Delete Policy   (%s) (%v) ", policyName, err)
		return diag.FromErr(err)
	}
	d.SetId("")
	return nil
}

func dataToPolicy(name string, d *schema.ResourceData) bigip.Policy {
	var p bigip.Policy
	values := []string{}

	polStr := strings.Split(name, "/")
	var partition string
	if len(polStr[:len(polStr)-1]) > 1 {
		partition = strings.Join(polStr[:len(polStr)-1], "/")
	} else {
		partition = polStr[:len(polStr)-1][0]
	}
	policyName := polStr[len(polStr)-1]

	if partition == "/Common" {
		values = append(values, "Drafts/")
	} else {
		par := partition + "/Drafts/"
		values = append(values, par)
	}
	values = append(values, policyName)
	// Join three strings into one.
	result := strings.Join(values, "")
	p.Name = result
	p.Strategy = d.Get("strategy").(string)
	p.Description = d.Get("description").(string)
	p.Controls = setToStringSlice(d.Get("controls").(*schema.Set))
	p.Requires = setToStringSlice(d.Get("requires").(*schema.Set))

	// Read rules from raw config to avoid TypeList state contamination.
	// When a rule is removed from the middle of a TypeList, Terraform merges
	// stale state values from the old index into the new index. Using
	// GetRawConfig ensures we only read what the user wrote in their config.
	var policyRules []bigip.PolicyRule
	rawConfig := d.GetRawConfig()
	rawRules := rawConfig.GetAttr("rule")
	ruleSchema := resourceBigipLtmPolicy().Schema["rule"].Elem.(*schema.Resource).Schema
	actionSchema := ruleSchema["action"].Elem.(*schema.Resource).Schema
	conditionSchema := ruleSchema["condition"].Elem.(*schema.Resource).Schema
	if ctyValIsSet(rawRules) {
		for _, rawRule := range rawRules.AsValueSlice() {
			var polRule bigip.PolicyRule
			polRule.Name = rawRule.GetAttr("name").AsString()
			if desc := rawRule.GetAttr("description"); ctyValIsSet(desc) {
				polRule.Description = desc.AsString()
			}

			var policyRulesActions []bigip.PolicyRuleAction
			rawActions := rawRule.GetAttr("action")
			if ctyValIsSet(rawActions) {
				for _, rawAction := range rawActions.AsValueSlice() {
					var a bigip.PolicyRuleAction
					actionMap := ctyObjectToMap(rawAction, actionSchema)
					mapEntity(actionMap, &a)
					if a.Disable {
						a.Disable = true
						a.Policy = ""
						a.Select = false
						a.Forward = false
						a.Pool = ""
					}
					if a.Flow {
						connExplicit := false
						if rawAction.Type().IsObjectType() && rawAction.Type().HasAttribute("connection") {
							connExplicit = ctyValIsSet(rawAction.GetAttr("connection"))
						}
						if !connExplicit {
							a.Connection = false
						}
					}
					policyRulesActions = append(policyRulesActions, a)
				}
			}

			var policyRuleConditions []bigip.PolicyRuleCondition
			rawConditions := rawRule.GetAttr("condition")
			if ctyValIsSet(rawConditions) {
				for _, rawCondition := range rawConditions.AsValueSlice() {
					var a bigip.PolicyRuleCondition
					conditionMap := ctyObjectToMap(rawCondition, conditionSchema)
					mapEntity(conditionMap, &a)
					policyRuleConditions = append(policyRuleConditions, a)
				}
			}

			polRule.Actions = policyRulesActions
			polRule.Conditions = policyRuleConditions
			policyRules = append(policyRules, polRule)
		}
	}
	p.Rules = policyRules

	// ruleCount := d.Get("rule.#").(int)
	// p.Rules = make([]bigip.PolicyRule, 0, ruleCount)
	// for i := 0; i < ruleCount; i++ {
	//	var r bigip.PolicyRule
	//	prefix := fmt.Sprintf("rule.%d", i)
	//	r.Name = d.Get(prefix + ".name").(string)
	//
	//	actionCount := d.Get(prefix + ".action.#").(int)
	//	log.Printf("[INFO] actionCount:%+v", actionCount)
	//	r.Actions = make([]bigip.PolicyRuleAction, actionCount)
	//	for x := 0; x < actionCount; x++ {
	//		var a bigip.PolicyRuleAction
	//		mapEntity(d.Get(fmt.Sprintf("%s.action.%d", prefix, x)).(map[string]interface{}), &a)
	//		log.Printf("[INFO] actions:%+v", a)
	//		if a.Disable {
	//			a.Disable = true
	//			a.Select = false
	//			a.Forward = false
	//			a.Policy = ""
	//			a.Pool = ""
	//		}
	//		r.Actions[x] = a
	//	}
	//
	//	conditionCount := d.Get(prefix + ".condition.#").(int)
	//	r.Conditions = make([]bigip.PolicyRuleCondition, conditionCount)
	//	for x := 0; x < conditionCount; x++ {
	//		var c bigip.PolicyRuleCondition
	//		mapEntity(d.Get(fmt.Sprintf("%s.condition.%d", prefix, x)).(map[string]interface{}), &c)
	//		r.Conditions[x] = c
	//	}
	//	p.Rules = append(p.Rules, r)
	// }

	return p
}

func policyToData(p *bigip.Policy, d *schema.ResourceData) diag.Diagnostics {

	if p.Strategy != "" {
		re := regexp.MustCompile("/([a-zA-z0-9? ,_-]+)/([a-zA-z0-9? ,._-]+)")
		match := re.FindStringSubmatch(p.Strategy)
		if match == nil {
			return diag.FromErr(fmt.Errorf("failed to match regex"))
		}
		strategyName := match[2]

		if err := d.Set("strategy", strategyName); err != nil {
			return diag.FromErr(fmt.Errorf("[DEBUG] Error saving Strategy   state for Policy (%s): %s", d.Id(), err))
		}
	}
	if err := d.Set("controls", makeStringSet(&p.Controls)); err != nil {
		return diag.FromErr(fmt.Errorf("[DEBUG] Error saving Controls  state for Policy (%s): %s", d.Id(), err))
	}
	if err := d.Set("requires", makeStringSet(&p.Requires)); err != nil {
		return diag.FromErr(fmt.Errorf("[DEBUG] Error saving Requires  state for Policy (%s): %s", d.Id(), err))
	}

	if val, ok := d.GetOk("description"); ok {
		p.Description = val.(string)
	}

	_ = d.Set("name", p.FullPath)

	if len(p.Rules) > 0 {
		sort.Slice(p.Rules, func(i, j int) bool {
			return p.Rules[i].Ordinal < p.Rules[j].Ordinal
		})

		rule := flattenPolicyRules(p.Rules)

		err := d.Set("rule", rule)
		if err != nil {
			return diag.FromErr(err)
		}
	}

	return nil
}

func flattenPolicyRules(rules []bigip.PolicyRule) []interface{} {
	att := make([]interface{}, len(rules))
	for i, v := range rules {
		obj := make(map[string]interface{})

		if v.Name != "" {
			obj["name"] = v.Name
		}
		if v.Description != "" {
			obj["description"] = v.Description
		}

		if len(v.Actions) > 0 {
			r := flattenPolicyRuleActions(v.Actions)
			obj["action"] = r
		}

		if len(v.Conditions) > 0 {
			r := flattenPolicyRuleConditions(v.Conditions)
			obj["condition"] = r
		}

		att[i] = obj
	}
	return att
}

func flattenPolicyRuleActions(actions []bigip.PolicyRuleAction) []interface{} {
	att := make([]interface{}, len(actions))
	for x, a := range actions {
		att[x] = interfaceToResourceData(a)
	}
	return att
}

func flattenPolicyRuleConditions(conditions []bigip.PolicyRuleCondition) []interface{} {
	att := make([]interface{}, len(conditions))
	for x, a := range conditions {
		att[x] = interfaceToResourceData(a)
	}
	return att
}

func interfaceToResourceData(a interface{}) map[string]interface{} {
	obj := make(map[string]interface{})
	v := reflect.ValueOf(a)
	for i := 0; i < v.NumField(); i++ {
		fn := toSnakeCase(v.Type().Field(i).Name)
		if fn != "name" && fn != "generation" {
			fv := v.Field(i).Interface()
			if (v.Field(i).Kind() == reflect.Slice && fv != nil) || fv != reflect.Zero(v.Field(i).Type()).Interface() {
				obj[fn] = fv
			}
		}
	}
	return obj
}
