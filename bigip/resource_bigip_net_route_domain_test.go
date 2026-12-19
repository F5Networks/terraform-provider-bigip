/*
Original work from https://github.com/DealerDotCom/terraform-provider-bigip
Modifications Copyright 2019 F5 Networks Inc.
This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0.
If a copy of the MPL was not distributed with this file,You can obtain one at https://mozilla.org/MPL/2.0/.
*/
package bigip

import (
	"fmt"
	"path"
	"testing"

	bigip "github.com/f5devcentral/go-bigip"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// Route domain 101 and VLAN /Common/test-rd-vlan are used only by these tests.
const (
	testRouteDomainID   = 101
	testRouteDomainName = "test-rd-101"
	testRouteDomainVlan = "/Common/test-rd-vlan"
	testSecondRDID      = 100
	testSecondRDName    = "test-rd-100"
	testTaggedVlan      = "/Common/test-rd-vlan-tagged"
	testTaggedVlanTag   = 200
)

// testAcctPreCheckRouteDomainWithVlan prepares the environment for the tests.
// The route domain is managed by the resource under test, so the precheck
// only removes any leftover copy from a previous failed run. The VLAN is not
// managed by a resource here, so the precheck creates it when missing.
// Cleanup is registered VLAN first so that, since t.Cleanup runs last-in
// first-out, the route domain is deleted before the VLAN it may reference.
// Objects that already existed before the test are left alone.
func testAcctPreCheckRouteDomainWithVlan(t *testing.T) {
	t.Helper()
	testAcctPreCheck(t)

	client := testAcctBuildRawClient(t)

	if ensureVlanExists(t, client, testRouteDomainVlan) {
		t.Cleanup(func() {
			if err := client.DeleteVlan(path.Base(testRouteDomainVlan)); err != nil {
				t.Errorf("error deleting vlan %s: %s", testRouteDomainVlan, err)
			}
		})
	}
	if ensureTaggedVlanExists(t, client, testTaggedVlan, testTaggedVlanTag) {
		t.Cleanup(func() {
			if err := client.DeleteVlan(path.Base(testTaggedVlan)); err != nil {
				t.Errorf("error deleting vlan %s: %s", testTaggedVlan, err)
			}
		})
	}

	deleteRouteDomainIfExists(t, client, testRouteDomainName)
	t.Cleanup(func() {
		deleteRouteDomainIfExists(t, client, testRouteDomainName)
	})
	deleteRouteDomainIfExists(t, client, testSecondRDName)
	t.Cleanup(func() {
		deleteRouteDomainIfExists(t, client, testSecondRDName)
	})
}

// ensureTaggedVlanExists creates a VLAN with the given tag if it does not
// already exist. It reports whether this call created the VLAN.
func ensureTaggedVlanExists(t *testing.T, client *bigip.BigIP, fullPath string, tag int) bool {
	t.Helper()
	vlan, err := client.Vlan(fullPath)
	if err == nil && vlan != nil {
		return false
	}
	if err != nil && !IsNotFoundError(err) {
		t.Fatalf("error checking vlan %s: %s", fullPath, err)
	}
	if err := client.CreateVlan(&bigip.Vlan{Name: path.Base(fullPath), Partition: TestPartition, Tag: tag}); err != nil {
		t.Fatalf("error creating vlan %s: %s", fullPath, err)
	}
	return true
}

// deleteRouteDomainIfExists deletes the named route domain when it is on the device.
func deleteRouteDomainIfExists(t *testing.T, client *bigip.BigIP, name string) {
	t.Helper()
	rds, err := client.RouteDomains()
	if err != nil {
		t.Fatalf("error listing route domains: %s", err)
	}
	for _, rd := range rds.RouteDomains {
		if rd.Name == name {
			if err := client.DeleteRouteDomain(name); err != nil {
				t.Fatalf("error deleting route domain %s: %s", name, err)
			}
			return
		}
	}
}

// ensureVlanExists creates an untagged VLAN with the given full path if it
// does not already exist. It reports whether this call created the VLAN.
func ensureVlanExists(t *testing.T, client *bigip.BigIP, fullPath string) bool {
	t.Helper()
	vlan, err := client.Vlan(fullPath)
	if err == nil && vlan != nil {
		return false
	}
	if err != nil && !IsNotFoundError(err) {
		t.Fatalf("error checking vlan %s: %s", fullPath, err)
	}
	if err := client.CreateVlan(&bigip.Vlan{Name: path.Base(fullPath), Partition: TestPartition, Tag: 0}); err != nil {
		t.Fatalf("error creating vlan %s: %s", fullPath, err)
	}
	return true
}

func testCheckRouteDomainExists(name string, exists bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		client := testAccProvider.Meta().(*bigip.BigIP)
		rds, err := client.RouteDomains()
		if err != nil {
			return err
		}
		found := false
		for _, rd := range rds.RouteDomains {
			if rd.Name == name {
				found = true
				break
			}
		}
		if exists && !found {
			return fmt.Errorf("route domain %s was not created", name)
		}
		if !exists && found {
			return fmt.Errorf("route domain %s still exists", name)
		}
		return nil
	}
}

// testCheckRouteDomainOnDevice reads the route domain back from the device
// and checks its strict mode and VLAN list. This catches a write that the API
// accepted but did not apply.
func testCheckRouteDomainOnDevice(name string, id int, strict bool, vlans []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		client := testAccProvider.Meta().(*bigip.BigIP)
		rds, err := client.RouteDomains()
		if err != nil {
			return err
		}
		for _, rd := range rds.RouteDomains {
			if rd.Name != name {
				continue
			}
			if rd.ID != id {
				return fmt.Errorf("route domain %s has id %d on device, want %d", name, rd.ID, id)
			}
			wantStrict := "disabled"
			if strict {
				wantStrict = "enabled"
			}
			if rd.Strict != wantStrict {
				return fmt.Errorf("route domain %s strict is %q on device, want %q", name, rd.Strict, wantStrict)
			}
			if !sameStringSet(rd.Vlans, vlans) {
				return fmt.Errorf("route domain %s vlans are %v on device, want %v", name, rd.Vlans, vlans)
			}
			return nil
		}
		return fmt.Errorf("route domain %s not found on device", name)
	}
}

// sameStringSet reports whether a and b contain the same elements, ignoring order.
func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[string]int, len(a))
	for _, v := range a {
		counts[v]++
	}
	for _, v := range b {
		counts[v]--
		if counts[v] < 0 {
			return false
		}
	}
	return true
}

func testCheckRouteDomainsDestroyed(s *terraform.State) error {
	client := testAccProvider.Meta().(*bigip.BigIP)
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "bigip_net_route_domain" {
			continue
		}
		rds, err := client.RouteDomains()
		if err != nil {
			return err
		}
		for _, rd := range rds.RouteDomains {
			if rd.Name == rs.Primary.ID || rd.FullPath == rs.Primary.ID {
				return fmt.Errorf("route domain %s still exists", rs.Primary.ID)
			}
		}
	}
	return nil
}

// testAccBigipNetRouteDomainMultiConfig declares a second route domain and
// attaches the tagged VLAN to the primary route domain.
func testAccBigipNetRouteDomainMultiConfig() string {
	return fmt.Sprintf(`
resource "bigip_net_route_domain" "primary" {
	name            = "%s"
	route_domain_id = %d
	strict          = false
	vlans           = ["%s", "%s"]
}

resource "bigip_net_route_domain" "secondary" {
	name            = "%s"
	route_domain_id = %d
	strict          = true
	vlans           = []
}
`, testRouteDomainName, testRouteDomainID, testRouteDomainVlan, testTaggedVlan, testSecondRDName, testSecondRDID)
}

func testAccBigipNetRouteDomainConfig(strict bool, vlans string) string {
	return fmt.Sprintf(`
resource "bigip_net_route_domain" "test" {
	name            = "%s"
	route_domain_id = %d
	strict          = %t
	vlans           = [%s]
}
`, testRouteDomainName, testRouteDomainID, strict, vlans)
}

func TestAccBigipNetRouteDomain_create(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAcctPreCheckRouteDomainWithVlan(t) },
		Providers:    testAccProviders,
		CheckDestroy: testCheckRouteDomainsDestroyed,
		Steps: []resource.TestStep{
			{
				Config: testAccBigipNetRouteDomainConfig(true, ""),
				Check: resource.ComposeTestCheckFunc(
					testCheckRouteDomainExists(testRouteDomainName, true),
					testCheckRouteDomainOnDevice(testRouteDomainName, testRouteDomainID, true, nil),
					resource.TestCheckResourceAttr("bigip_net_route_domain.test", "name", testRouteDomainName),
					resource.TestCheckResourceAttr("bigip_net_route_domain.test", "route_domain_id", fmt.Sprint(testRouteDomainID)),
					resource.TestCheckResourceAttr("bigip_net_route_domain.test", "strict", "true"),
					resource.TestCheckResourceAttr("bigip_net_route_domain.test", "vlans.#", "0"),
				),
			},
			{
				// Re-applying the same config must produce an empty plan.
				Config:   testAccBigipNetRouteDomainConfig(true, ""),
				PlanOnly: true,
			},
		},
	})
}

func TestAccBigipNetRouteDomain_update(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAcctPreCheckRouteDomainWithVlan(t) },
		Providers:    testAccProviders,
		CheckDestroy: testCheckRouteDomainsDestroyed,
		Steps: []resource.TestStep{
			{
				Config: testAccBigipNetRouteDomainConfig(true, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bigip_net_route_domain.test", "strict", "true"),
				),
			},
			{
				// Toggle strict isolation off and attach a VLAN.
				Config: testAccBigipNetRouteDomainConfig(false, fmt.Sprintf(`"%s"`, testRouteDomainVlan)),
				Check: resource.ComposeTestCheckFunc(
					testCheckRouteDomainExists(testRouteDomainName, true),
					testCheckRouteDomainOnDevice(testRouteDomainName, testRouteDomainID, false, []string{testRouteDomainVlan}),
					resource.TestCheckResourceAttr("bigip_net_route_domain.test", "strict", "false"),
					resource.TestCheckResourceAttr("bigip_net_route_domain.test", "vlans.#", "1"),
					resource.TestCheckResourceAttr("bigip_net_route_domain.test", "vlans.0", testRouteDomainVlan),
				),
			},
			{
				// Re-applying the same config must produce an empty plan.
				Config:   testAccBigipNetRouteDomainConfig(false, fmt.Sprintf(`"%s"`, testRouteDomainVlan)),
				PlanOnly: true,
			},
			{
				// Detach the VLAN and restore strict isolation.
				Config: testAccBigipNetRouteDomainConfig(true, ""),
				Check: resource.ComposeTestCheckFunc(
					testCheckRouteDomainOnDevice(testRouteDomainName, testRouteDomainID, true, nil),
					resource.TestCheckResourceAttr("bigip_net_route_domain.test", "strict", "true"),
					resource.TestCheckResourceAttr("bigip_net_route_domain.test", "vlans.#", "0"),
				),
			},
			{
				// Re-applying the same config must produce an empty plan.
				Config:   testAccBigipNetRouteDomainConfig(true, ""),
				PlanOnly: true,
			},
		},
	})
}

func TestAccBigipNetRouteDomain_import(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAcctPreCheckRouteDomainWithVlan(t) },
		Providers:    testAccProviders,
		CheckDestroy: testCheckRouteDomainsDestroyed,
		Steps: []resource.TestStep{
			{
				Config: testAccBigipNetRouteDomainConfig(true, ""),
			},
			{
				ResourceName:      "bigip_net_route_domain.test",
				ImportState:       true,
				ImportStateId:     testRouteDomainName,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccBigipNetRouteDomain_multi covers two non-zero route domains, with an
// untagged and a tagged VLAN attached to the primary route domain.
func TestAccBigipNetRouteDomain_multi(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAcctPreCheckRouteDomainWithVlan(t) },
		Providers:    testAccProviders,
		CheckDestroy: testCheckRouteDomainsDestroyed,
		Steps: []resource.TestStep{
			{
				Config: testAccBigipNetRouteDomainMultiConfig(),
				Check: resource.ComposeTestCheckFunc(
					testCheckRouteDomainOnDevice(testRouteDomainName, testRouteDomainID, false, []string{testRouteDomainVlan, testTaggedVlan}),
					testCheckRouteDomainOnDevice(testSecondRDName, testSecondRDID, true, nil),
					resource.TestCheckResourceAttr("bigip_net_route_domain.primary", "vlans.#", "2"),
					resource.TestCheckResourceAttr("bigip_net_route_domain.secondary", "route_domain_id", fmt.Sprint(testSecondRDID)),
				),
			},
			{
				// Re-applying the same config must produce an empty plan.
				Config:   testAccBigipNetRouteDomainMultiConfig(),
				PlanOnly: true,
			},
		},
	})
}
