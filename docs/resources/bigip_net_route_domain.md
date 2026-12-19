---
layout: "bigip"
page_title: "BIG-IP: bigip_net_route_domain"
subcategory: "Network"
description: |-
  Provides details about bigip_net_route_domain resource
---

# bigip\_net\_route\_domain

`bigip_net_route_domain` Manages a route domain configuration (`/tm/net/route-domain`).

For resources should be named with their "full path". The full path is the combination of the partition + name of the resource. For example /Common/my-pool.


## Example Usage


```hcl
resource "bigip_net_route_domain" "rd50" {
  name            = "50"
  route_domain_id = 50
  strict          = true
  vlans           = ["/Common/vlan1"]
}
```

### Multiple route domains with a tagged VLAN

```hcl
resource "bigip_net_route_domain" "primary" {
  name            = "100"
  route_domain_id = 100
  strict          = false
  vlans           = ["/Common/vlan1", "/Common/vlan-tagged"]
}

resource "bigip_net_route_domain" "secondary" {
  name            = "101"
  route_domain_id = 101
  strict          = true
}
```

## Argument Reference

* `name` - (Required, Forces new resource) Name of the route domain. A partition-qualified name such as `/Common/my-rd` is accepted and treated as equal to `my-rd`.

* `route_domain_id` - (Required, Forces new resource) Numeric ID of the route domain, between `0` and `65534`.

* `strict` - (Optional) Enables or disables strict isolation for the route domain. Defaults to `true`. Changing this value updates the route domain in place.

* `vlans` - (Optional) Full list of VLANs that are members of the route domain, as full paths (for example `/Common/vlan1`). This is the complete membership, not an addition to existing members: VLANs attached outside Terraform are shown as drift on the next plan. Setting `vlans = []` (or removing the attribute) detaches every VLAN from the route domain on the next apply.

## Attribute Reference

* `id` - The name of the route domain.

## Import

Route domains are imported using the route domain name, not the numeric `route_domain_id`, for example:

```
terraform import bigip_net_route_domain.rd50 50
```
