package apk

import (
	"bytes"
	"testing"

	androidruntime "github.com/nsgo-dev/nsgo/internal/platform/android/runtime"
)

func hasAndroidAttr(n *xmlNode, name string) bool {
	id := androidAttrs[name].id
	for _, a := range n.attrs {
		if a.id == id {
			return true
		}
	}
	return false
}

func TestManifestVerifiedAppLinkHosts(t *testing.T) {
	links := []struct {
		entry, host, pathAttr, pathValue string
	}{
		{"example.com", "example.com", "", ""},
		{"shop.example.com/orders/*", "shop.example.com", "pathPattern", "/orders/.*"},
		{"links.example.com/invite", "links.example.com", "path", "/invite"},
		{"docs.example.com/files/*.pdf", "docs.example.com", "pathPattern", `/files/.*\.pdf`},
	}
	entries := make([]string, len(links))
	for i, link := range links {
		entries[i] = link.entry
	}
	for _, schemes := range [][]string{nil, {"example"}} {
		m := Manifest{Package: "dev.nsgo.links", URLSchemes: schemes, AppLinks: entries}
		data, err := EncodeManifest(androidruntime.Manifest, m)
		if err != nil {
			t.Fatal(err)
		}
		activity := decodeXML(t, data).root.child(t, "application").child(t, "activity")
		if got := activity.attr(t, "launchMode"); got.kind != typeInt || got.data != 2 {
			t.Fatal("App Links must reuse the running task")
		}
		if len(activity.kids) != 1+len(schemes)+len(links) {
			t.Fatalf("filters=%d", len(activity.kids))
		}
		for i, link := range links {
			filter := activity.kids[1+len(schemes)+i]
			if filter.name != "intent-filter" {
				t.Fatal("not an intent filter")
			}
			if attr := filter.attr(t, "autoVerify"); attr.kind != typeBool || attr.data != ^uint32(0) {
				t.Fatalf("autoVerify=%+v", attr)
			}
			data := filter.child(t, "data")
			if data.string(t, "scheme") != "https" || data.string(t, "host") != link.host {
				t.Fatalf("host %q data=%+v", link.host, data)
			}
			for _, attr := range []string{"path", "pathPattern"} {
				if hasAndroidAttr(data, attr) != (attr == link.pathAttr) {
					t.Fatalf("entry %q android:%s present = %v, want %v", link.entry, attr, hasAndroidAttr(data, attr), attr == link.pathAttr)
				}
			}
			if link.pathAttr != "" && data.string(t, link.pathAttr) != link.pathValue {
				t.Fatalf("entry %q android:%s = %q, want %q", link.entry, link.pathAttr, data.string(t, link.pathAttr), link.pathValue)
			}
			if filter.child(t, "action").string(t, "name") != "android.intent.action.VIEW" || len(filter.kids) != 4 {
				t.Fatal("App Link filter lost VIEW/categories")
			}
		}
		root, err := appManifest(androidruntime.Manifest, m)
		if err != nil {
			t.Fatal(err)
		}
		pb, err := protoElement(root, true, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, link := range links {
			if !bytes.Contains(pb, []byte(link.host)) {
				t.Fatalf("AAB manifest omitted host %q", link.host)
			}
			if link.pathValue != "" && !bytes.Contains(pb, []byte(link.pathValue)) {
				t.Fatalf("AAB manifest omitted path %q", link.pathValue)
			}
		}
		verify := pbString(pbString(pbString(nil, 1, androidNS), 2, "autoVerify"), 3, "true")
		verify = pbVarint(verify, 5, 0x010104ee)
		verify = pbBytes(verify, 6, pbBytes(nil, 7, pbVarint(nil, 8, 1)))
		if bytes.Count(pb, verify) != len(entries) {
			t.Fatal("AAB autoVerify is not a typed framework boolean for every host")
		}
	}
}
