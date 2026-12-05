// Package migration imports and plans a narrow OpenWrt DHCP/DNS cohort offline.
package migration

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"regexp"
	"strings"
	"unicode/utf8"
)

type SelectionFile struct {
	Version        int         `json:"version"`
	LocalDNSSuffix string      `json:"local_dns_suffix,omitempty"`
	Select         []Selection `json:"select"`
}
type Selection struct {
	Type  string `json:"type"`
	Index int    `json:"index"`
	ID    string `json:"id"`
}
type Desired struct {
	Version        int      `json:"version"`
	LocalDNSSuffix string   `json:"local_dns_suffix,omitempty"`
	Records        []Record `json:"records"`
	Delete         []string `json:"delete,omitempty"`
}
type Record struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	IPv4       string `json:"ipv4"`
	MAC        string `json:"mac,omitempty"`
	Name       string `json:"name,omitempty"`
	PublishDNS *bool  `json:"publish_dns,omitempty"`
}
type Baseline struct {
	Version        int              `json:"version"`
	LocalDNSSuffix string           `json:"local_dns_suffix,omitempty"`
	Records        []BaselineRecord `json:"records"`
	UnmanagedIDs   []string         `json:"unmanaged_ids,omitempty"`
}
type BaselineRecord struct {
	Record
	Owned bool `json:"owned"`
}

const (
	version          = 1
	maxDocumentBytes = 8 << 20
)

var (
	errDocument  = errors.New("invalid migration document")
	errSelection = errors.New("invalid DHCP/DNS selection")
	errRecord    = errors.New("invalid DHCP/DNS record or suffix")
	errCollision = errors.New("conflicting DHCP/DNS identifiers or records")
	managedID    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	uciID        = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
	dnsLabel     = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
)

// A shape lists exact object keys. Arrays of objects need a child shape;
// the typed decode checks the remaining value types after this key check.
type shape struct {
	required []string
	optional []string
	arrays   map[string]shape
}

var (
	selectionShape = shape{
		required: []string{"version", "select"}, optional: []string{"local_dns_suffix"},
		arrays: map[string]shape{"select": {required: []string{"type", "index", "id"}}},
	}
	desiredShape = shape{
		required: []string{"version", "records"}, optional: []string{"local_dns_suffix", "delete"},
		arrays: map[string]shape{"records": {required: []string{"id", "type", "ipv4"}, optional: []string{"mac", "name", "publish_dns"}}},
	}
	baselineShape = shape{
		required: []string{"version", "records"}, optional: []string{"local_dns_suffix", "unmanaged_ids"},
		arrays: map[string]shape{"records": {required: []string{"id", "type", "ipv4", "owned"}, optional: []string{"mac", "name", "publish_dns"}}},
	}
)

func (s shape) valid(data []byte) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return false
	}
	keys := make(map[string]bool)
	for d.More() {
		tok, err := d.Token()
		key, ok := tok.(string)
		if err != nil || !ok || keys[key] {
			return false
		}
		if !contains(s.required, key) && !contains(s.optional, key) {
			return false
		}
		keys[key] = true
		var raw json.RawMessage
		if d.Decode(&raw) != nil || bytes.Equal(raw, []byte("null")) || bytes.Equal(raw, []byte(`""`)) {
			return false
		}
		if child, ok := s.arrays[key]; ok {
			a := json.NewDecoder(bytes.NewReader(raw))
			if tok, err := a.Token(); err != nil || tok != json.Delim('[') {
				return false
			}
			for a.More() {
				var item json.RawMessage
				if a.Decode(&item) != nil || !child.valid(item) {
					return false
				}
			}
			if tok, err := a.Token(); err != nil || tok != json.Delim(']') {
				return false
			}
		}
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') {
		return false
	}
	if _, err := d.Token(); err != io.EOF {
		return false
	}
	for _, key := range s.required {
		if !keys[key] {
			return false
		}
	}
	return true
}

func contains(values []string, key string) bool {
	for _, value := range values {
		if value == key {
			return true
		}
	}
	return false
}

func decode(r io.Reader, schema shape, dst any) error {
	data, err := io.ReadAll(io.LimitReader(r, maxDocumentBytes+1))
	if err != nil || len(data) > maxDocumentBytes || !utf8.Valid(data) || !schema.valid(data) || json.Unmarshal(data, dst) != nil {
		return errDocument
	}
	return nil
}

func DecodeSelection(r io.Reader) (SelectionFile, error) {
	var input SelectionFile
	if err := decode(r, selectionShape, &input); err != nil {
		return SelectionFile{}, err
	}
	return normalizeSelection(input)
}

func DecodeDesired(r io.Reader) (Desired, error) {
	var input Desired
	if err := decode(r, desiredShape, &input); err != nil {
		return Desired{}, err
	}
	return normalizeDesired(input)
}

func DecodeBaseline(r io.Reader) (Baseline, error) {
	var input Baseline
	if err := decode(r, baselineShape, &input); err != nil {
		return Baseline{}, err
	}
	return normalizeBaseline(input)
}

func supportedType(t string) bool {
	return t == "host" || t == "hostrecord" || t == "domain"
}

func normalizeSelection(pick SelectionFile) (SelectionFile, error) {
	if pick.Version != version || len(pick.Select) == 0 {
		return SelectionFile{}, errSelection
	}
	suffix, err := normalizeSuffix(pick.LocalDNSSuffix)
	if err != nil {
		return SelectionFile{}, err
	}
	pick.LocalDNSSuffix = suffix
	type position struct {
		kind  string
		index int
	}
	positions := make(map[position]bool)
	ids := make(map[string]bool)
	for _, p := range pick.Select {
		if !supportedType(p.Type) || p.Index < 0 || !managedID.MatchString(p.ID) {
			return SelectionFile{}, errSelection
		}
		key := position{p.Type, p.Index}
		if ids[p.ID] || positions[key] {
			return SelectionFile{}, errSelection
		}
		ids[p.ID], positions[key] = true, true
	}
	return pick, nil
}

func normalizeDesired(d Desired) (Desired, error) {
	if d.Version != version || d.Records == nil {
		return Desired{}, errDocument
	}
	suffix, err := normalizeSuffix(d.LocalDNSSuffix)
	if err != nil {
		return Desired{}, err
	}
	out := Desired{Version: version, LocalDNSSuffix: suffix, Records: make([]Record, 0, len(d.Records)), Delete: d.Delete}
	ids := make(map[string]bool)
	for _, record := range d.Records {
		r, err := normalizeRecord(record, suffix, true)
		if err != nil {
			return Desired{}, err
		}
		out.Records = append(out.Records, r)
		ids[r.ID] = true
	}
	for _, id := range d.Delete {
		if !managedID.MatchString(id) || ids[id] {
			return Desired{}, errCollision
		}
		ids[id] = true
	}
	if err := validateRecords(out.Records, suffix); err != nil {
		return Desired{}, err
	}
	return out, nil
}

func normalizeBaseline(b Baseline) (Baseline, error) {
	if b.Version != version || b.Records == nil {
		return Baseline{}, errDocument
	}
	suffix, err := normalizeSuffix(b.LocalDNSSuffix)
	if err != nil {
		return Baseline{}, err
	}
	out := Baseline{Version: version, LocalDNSSuffix: suffix, Records: make([]BaselineRecord, 0, len(b.Records)), UnmanagedIDs: b.UnmanagedIDs}
	ids := make(map[string]bool)
	records := make([]Record, 0, len(b.Records))
	for _, row := range b.Records {
		r, err := normalizeRecord(row.Record, suffix, row.Owned)
		if err != nil {
			return Baseline{}, err
		}
		out.Records = append(out.Records, BaselineRecord{Record: r, Owned: row.Owned})
		records = append(records, r)
		ids[r.ID] = true
	}
	for _, id := range b.UnmanagedIDs {
		if !uciID.MatchString(id) || ids[id] {
			return Baseline{}, errCollision
		}
		ids[id] = true
	}
	if err := validateRecords(records, suffix); err != nil {
		return Baseline{}, err
	}
	return out, nil
}

func normalizeSuffix(suffix string) (string, error) {
	if suffix == "" {
		return "", nil
	}
	return normalizeDNS(suffix, false)
}

func normalizeDNS(name string, multiLabel bool) (string, error) {
	name = strings.TrimSuffix(name, ".")
	if len(name) > 253 || (multiLabel && !strings.Contains(name, ".")) {
		return "", errRecord
	}
	for _, label := range strings.Split(name, ".") {
		if !dnsLabel.MatchString(label) {
			return "", errRecord
		}
	}
	return strings.ToLower(name), nil
}

// suffix must already be canonical, or empty when no suffix was specified.
func normalizeRecord(r Record, suffix string, managed bool) (Record, error) {
	if (managed && !managedID.MatchString(r.ID)) || (!managed && !uciID.MatchString(r.ID)) || !supportedType(r.Type) {
		return Record{}, errRecord
	}
	ip, err := netip.ParseAddr(r.IPv4)
	if err != nil || !ip.Is4() || ip.IsUnspecified() || ip.IsMulticast() || ip == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return Record{}, errRecord
	}
	r.IPv4 = ip.String()
	if r.Type != "host" {
		if r.MAC != "" || r.PublishDNS != nil {
			return Record{}, errRecord
		}
		r.Name, err = normalizeDNS(r.Name, true)
		if err != nil {
			return Record{}, err
		}
		return r, nil
	}
	mac, err := net.ParseMAC(r.MAC)
	if err != nil || len(mac) != 6 || mac[0]&1 != 0 || bytes.Equal(mac, []byte{0, 0, 0, 0, 0, 0}) {
		return Record{}, errRecord
	}
	r.MAC = mac.String()
	if r.Name != "" && !dnsLabel.MatchString(r.Name) {
		return Record{}, errRecord
	}
	r.Name = strings.ToLower(r.Name)
	if r.PublishDNS != nil {
		if *r.PublishDNS && (r.Name == "" || suffix == "" || len(r.Name)+1+len(suffix) > 253) {
			return Record{}, errRecord
		}
		r.PublishDNS = new(*r.PublishDNS)
	}
	return r, nil
}

func validateRecords(records []Record, suffix string) error {
	ids, names, macs, ips := make(map[string]bool), make(map[string]bool), make(map[string]bool), make(map[string]bool)
	for _, record := range records {
		r, err := normalizeRecord(record, suffix, false)
		if err != nil {
			return err
		}
		if ids[r.ID] {
			return errCollision
		}
		ids[r.ID] = true
		if r.Type == "host" {
			if macs[r.MAC] || ips[r.IPv4] {
				return errCollision
			}
			macs[r.MAC], ips[r.IPv4] = true, true
			if r.PublishDNS == nil || !*r.PublishDNS {
				continue
			}
			if names[r.Name] || names[r.Name+"."+suffix] {
				return errCollision
			}
			names[r.Name], names[r.Name+"."+suffix] = true, true
		} else {
			if names[r.Name] {
				return errCollision
			}
			names[r.Name] = true
		}
	}
	return nil
}
