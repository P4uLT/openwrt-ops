package migration

import (
	"strings"
	"testing"
)

const sampleDHCP = `# synthetic DHCP
config host 'source_first'
 option mac '02:00:00:00:00:01' # trailing comment
 option ip "192.0.2.10"
 option name client-a
 option dns '0'
config dnsmasq
 list server '192.0.2.53#53'
 option domain 'fixture.test'
config 'host'
 option mac '02:00:00:00:00:02'
 option ip '192.0.2.11'
config hostrecord
 option name 'NODE.FIXTURE.TEST.'
 option ip '192.0.2.10'
config domain
 option name 'alias.fixture.test'
 option ip '192.0.2.10'
config host
 option tag 'sensitive-sentinel'
`

func TestSelectDHCP(t *testing.T) {
	pick := SelectionFile{Version: 1, LocalDNSSuffix: "FIXTURE.TEST.", Select: []Selection{
		{Type: "host", Index: 0, ID: "z_first"}, {Type: "domain", Index: 0, ID: "b_alias"},
		{Type: "host", Index: 1, ID: "a_second"}, {Type: "hostrecord", Index: 0, ID: "c_record"},
	}}
	for name, data := range map[string]string{"LF": sampleDHCP, "CRLF": strings.ReplaceAll(sampleDHCP, "\n", "\r\n")} {
		t.Run(name, func(t *testing.T) {
			got, err := SelectDHCP([]byte(data), pick)
			if err != nil || len(got.Records) != 4 {
				t.Fatalf("valid mixed selection rejected: %v", err)
			}
			a, b, c, z := got.Records[0], got.Records[1], got.Records[2], got.Records[3]
			if got.Version != 1 || got.LocalDNSSuffix != fixtureSuffix || got.Delete != nil ||
				a.ID != "a_second" || a.Type != "host" || a.IPv4 != "192.0.2.11" || a.PublishDNS != nil ||
				b.ID != "b_alias" || b.Type != "domain" || b.Name != "alias.fixture.test" ||
				c.ID != "c_record" || c.Type != "hostrecord" || c.Name != "node.fixture.test" ||
				z.ID != "z_first" || z.Type != "host" || z.IPv4 != "192.0.2.10" || z.Name != "client-a" || z.PublishDNS == nil || *z.PublishDNS {
				t.Fatal("incorrect record order, identity or option normalization")
			}
		})
	}
	onlyFirst := pick
	onlyFirst.Select = pick.Select[:1:1]
	reject := func(t *testing.T, data string, input SelectionFile) {
		t.Helper()
		got, err := SelectDHCP([]byte(data), input)
		if err == nil || got.Version != 0 || got.Records != nil || strings.Contains(err.Error(), "sensitive-sentinel") {
			t.Fatalf("expected empty candidate and class-only error: %v", err)
		}
	}
	for name, line := range map[string]string{
		"duplicate option": "option ip 192.0.2.12", "list": "list name sensitive-sentinel", "instance": "option instance sensitive-sentinel",
		"tag": "option tag sensitive-sentinel", "disabled": "option disabled 1", "extra operand": "option name client-a sensitive-sentinel",
		"escape": `option name 'client\-a'`, "continuation": `option name client-a\`, "concatenation": `option name 'client-'"a"`, "empty value": `option name ''`,
	} {
		t.Run(name, func(t *testing.T) {
			reject(t, strings.Replace(sampleDHCP, "config dnsmasq", line+"\nconfig dnsmasq", 1), onlyFirst)
		})
	}
	for name, value := range map[string][2]string{
		"dual IP":       {"192.0.2.10", "192.0.2.10 192.0.2.11"},
		"dual MAC":      {"02:00:00:00:00:01", "02:00:00:00:00:01 02:00:00:00:00:02"},
		"dual name":     {"client-a", `'client-a client-b'`},
		"nonbinary dns": {"dns '0'", "dns 'false'"},
	} {
		t.Run(name, func(t *testing.T) { reject(t, strings.Replace(sampleDHCP, value[0], value[1], 1), onlyFirst) })
	}
	for name, tail := range map[string]string{"trailing header": "config host extra sensitive-sentinel\n", "trailing quote": "option tag 'sensitive-sentinel\n", "unknown statement": "unknown sensitive-sentinel\n"} {
		t.Run(name, func(t *testing.T) { reject(t, sampleDHCP+tail, onlyFirst) })
	}
	for name, sel := range map[string][]Selection{
		"duplicate position":       append(onlyFirst.Select, Selection{Type: "host", Index: 0, ID: "another"}),
		"duplicate ID":             append(onlyFirst.Select, Selection{Type: "host", Index: 1, ID: "z_first"}),
		"missing position":         append(onlyFirst.Select, Selection{Type: "host", Index: 3, ID: "another"}),
		"unsupported host counted": append(onlyFirst.Select, Selection{Type: "host", Index: 2, ID: "another"}),
	} {
		t.Run(name, func(t *testing.T) { input := pick; input.Select = sel; reject(t, sampleDHCP, input) })
	}
	t.Run("unsupported index before valid", func(t *testing.T) {
		const data = "config host\n option disabled 1\n" + sampleDHCP
		input := pick
		input.Select = []Selection{{Type: "host", Index: 1, ID: "node"}}
		got, err := SelectDHCP([]byte(data), input)
		if err != nil || len(got.Records) != 1 || got.Records[0].IPv4 != "192.0.2.10" {
			t.Fatalf("unsupported unselected header shifted index: %v", err)
		}
	})
}
