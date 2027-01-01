package main

import (
	"fmt"
	"slices"

	projectcfg "github.com/nsgo-dev/nsgo/project"
)

const associatedDomainsEntitlement = "com.apple.developer.associated-domains"

// appLinkHosts returns the distinct hosts of app_links entries in their declared order. Apple's Associated Domains name hosts alone, so a host with several paths appears once.
func appLinkHosts(entries []string) []string {
	var hosts []string
	seen := map[string]bool{}
	for _, entry := range entries {
		host, _ := projectcfg.SplitAppLink(entry)
		if host == "" || seen[host] {
			continue
		}
		seen[host] = true
		hosts = append(hosts, host)
	}
	return hosts
}

// appLinkDomains are full-app universal link entitlements. App Clips keep their separate appclips: domains and never inherit these claims.
func (p *project) appLinkDomains() []any {
	if p.clipParent != "" {
		return nil
	}
	var domains []any
	for _, host := range appLinkHosts(p.AppLinks) {
		domains = append(domains, "applinks:"+host)
	}
	return domains
}

// claimAppLinks restricts profile-provided Associated Domains to the full app's explicit declarations. Xcode-managed builds claim these same values when requesting the automatically provisioned profile.
func (p *project) claimAppLinks(entitlements, granted map[string]any) error {
	domains := p.appLinkDomains()
	if len(domains) == 0 {
		return nil
	}
	allowed, _ := granted[associatedDomainsEntitlement].([]any)
	for _, domain := range domains {
		if !slices.Contains(allowed, any("*")) && !slices.Contains(allowed, domain) {
			return fmt.Errorf("the provisioning profile does not grant Associated Domains for %s; enable the capability for %s and renew the profile", domain, p.ID)
		}
	}
	entitlements[associatedDomainsEntitlement] = domains
	return nil
}
