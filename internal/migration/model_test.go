package migration

import (
	"strings"
	"testing"
)

const fixtureSuffix = "fixture.test"

func TestDecodeV1(t *testing.T) {
	const host = `{"id":"node","type":"host","ipv4":"192.0.2.10","mac":"AA:00:00:00:00:01","name":"Node"}`
	doc := func(suffix, row string) string { return `{"version":1,` + suffix + `"records":[` + row + `]}` }
	const suffix = `"local_dns_suffix":"FIXTURE.TEST.",`
	for _, tc := range []struct {
		label, field string
		want         *bool
	}{
		{"omitted", "", nil}, {"false", `,"publish_dns":false`, new(false)}, {"true", `,"publish_dns":true`, new(true)},
	} {
		t.Run(tc.label, func(t *testing.T) {
			got, err := DecodeDesired(strings.NewReader(doc(suffix, strings.TrimSuffix(host, "}")+tc.field+"}")))
			if err != nil || len(got.Records) != 1 {
				t.Fatalf("valid document rejected: %v", err)
			}
			r := got.Records[0]
			if got.Version != 1 || got.LocalDNSSuffix != fixtureSuffix || r.MAC != "aa:00:00:00:00:01" || r.Name != "node" || (r.PublishDNS == nil) != (tc.want == nil) || (tc.want != nil && *r.PublishDNS != *tc.want) {
				t.Fatalf("incorrect canonical document: %+v, %+v", got, r)
			}
		})
	}
	for name, input := range map[string]string{
		"version": `{"version":2,"records":[]}`, "version fraction": `{"version":1.0,"records":[]}`,
		"nested duplicate": doc("", strings.Replace(host, `"id":"node"`, `"id":"node","\u0069d":"extra"`, 1)),
		"nested case":      doc("", strings.Replace(host, `"id"`, `"ID"`, 1)), "unknown": `{"version":1,"records":[],"unknown":true}`,
		"trailing": doc("", host) + `{}`, "missing array": `{"version":1}`, "null array": `{"version":1,"records":null}`,
		"null optional": doc(`"local_dns_suffix":null,`, host), "empty optional": doc(`"local_dns_suffix":"",`, host),
		"too large":              `{"version":1,"records":[]}` + strings.Repeat(" ", (8<<20)+1-len(`{"version":1,"records":[]}`)),
		"EUI-64":                 doc("", strings.Replace(host, "AA:00:00:00:00:01", "02:00:00:00:00:00:00:01", 1)),
		"multicast MAC":          doc("", strings.Replace(host, "AA:00:00:00:00:01", "03:00:00:00:00:01", 1)),
		"mapped IPv4":            doc("", strings.Replace(host, "192.0.2.10", "::ffff:192.0.2.10", 1)),
		"multicast IPv4":         doc("", strings.Replace(host, "192.0.2.10", "224.0.0.1", 1)),
		"wildcard":               doc("", `{"id":"node","type":"domain","name":"*.fixture.test","ipv4":"192.0.2.10"}`),
		"single DNS label":       doc("", `{"id":"node","type":"hostrecord","name":"node","ipv4":"192.0.2.10"}`),
		"DNS with dns option":    doc("", `{"id":"node","type":"hostrecord","name":"node.fixture.test","ipv4":"192.0.2.10","publish_dns":false}`),
		"multi-valued":           doc("", strings.Replace(host, "192.0.2.10", "192.0.2.10 192.0.2.11", 1)),
		"empty name":             doc("", strings.Replace(host, "Node", "", 1)),
		"publish without suffix": doc("", strings.TrimSuffix(host, "}")+`,"publish_dns":true}`),
		"publish without label":  doc(suffix, strings.Replace(host, `"name":"Node"`, `"publish_dns":true`, 1)),
		"invalid sentinel":       doc("", strings.Replace(host, "192.0.2.10", "sensitive-sentinel", 1)),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := DecodeDesired(strings.NewReader(input))
			if err == nil || got.Version != 0 || strings.Contains(err.Error(), "sensitive-sentinel") {
				t.Fatalf("expected empty result and class-only error: %v", err)
			}
		})
	}
	t.Run("baseline", func(t *testing.T) {
		base := func(row, tail string) string { return `{"version":1,"records":[` + row + `]` + tail + `}` }
		unowned := strings.Replace(strings.TrimSuffix(host, "}")+`,"owned":false}`, `"id":"node"`, `"id":"0Anonymous"`, 1)
		got, err := DecodeBaseline(strings.NewReader(base(unowned, `,"unmanaged_ids":["Other_1"]`)))
		if err != nil || len(got.Records) != 1 || got.Records[0].Owned || got.Records[0].ID != "0Anonymous" {
			t.Fatalf("valid baseline rejected: %v", err)
		}
		for _, input := range []string{base(host, ""), base(strings.TrimSuffix(host, "}")+`,"owned":null}`, ""), base(unowned, `,"unmanaged_ids":["0Anonymous"]`), base(strings.Replace(unowned, "false", "true", 1), "")} {
			if _, err := DecodeBaseline(strings.NewReader(input)); err == nil {
				t.Fatal("accepted invalid baseline")
			}
		}
	})
	t.Run("selection", func(t *testing.T) {
		const valid = `{"version":1,"local_dns_suffix":"FIXTURE.TEST.","select":[{"type":"domain","index":0,"id":"node"}]}`
		got, err := DecodeSelection(strings.NewReader(valid))
		if err != nil || got.LocalDNSSuffix != fixtureSuffix || len(got.Select) != 1 || got.Select[0] != (Selection{Type: "domain", Index: 0, ID: "node"}) {
			t.Fatalf("valid selection rejected: %v", err)
		}
		for _, input := range []string{strings.Replace(valid, `"index":0`, `"index":0.0`, 1), strings.Replace(valid, `,"index":0`, "", 1), strings.Replace(valid, `"index":0`, `"index":-1`, 1), `{"version":1,"select":[]}`} {
			if _, err := DecodeSelection(strings.NewReader(input)); err == nil {
				t.Fatal("accepted invalid selection")
			}
		}
	})
}

func TestValidateRecords(t *testing.T) {
	host := Record{ID: "node", Type: "host", IPv4: "192.0.2.10", MAC: "02:00:00:00:00:01", Name: "node", PublishDNS: new(true)}
	dns := Record{ID: "alias", Type: "domain", IPv4: "192.0.2.10", Name: "alias.fixture.test"}
	alias := dns
	alias.ID = "alias_two"
	alias.Name = "second.fixture.test"
	t.Run("aliases", func(t *testing.T) {
		if err := validateRecords([]Record{dns, alias}, fixtureSuffix); err != nil {
			t.Fatalf("distinct DNS aliases rejected: %v", err)
		}
	})
	collision := dns
	collision.Name = "NODE.FIXTURE.TEST."
	sameIP := host
	sameIP.ID = "other"
	sameIP.Name = "other"
	sameIP.MAC = "02:00:00:00:00:02"
	sameMAC := sameIP
	sameMAC.IPv4 = "192.0.2.11"
	sameMAC.MAC = host.MAC
	sameLabel := sameIP
	sameLabel.IPv4 = "192.0.2.11"
	sameLabel.Name = "NODE"
	for name, row := range map[string]Record{"published name": collision, "reservation IP": sameIP, "reservation MAC": sameMAC, "short label": sameLabel} {
		t.Run(name, func(t *testing.T) {
			if err := validateRecords([]Record{host, row}, fixtureSuffix); err == nil {
				t.Fatal("missed collision")
			}
		})
	}
}
