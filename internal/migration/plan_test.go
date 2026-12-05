package migration

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestBuildPlan(t *testing.T) {
	host := Record{ID: "client_a", Type: "host", IPv4: "192.0.2.10", MAC: "02:00:00:00:00:01", Name: "client-a", PublishDNS: new(true)}
	moved := host
	moved.IPv4 = "192.0.2.11"
	dns := Record{ID: "alias", Type: "hostrecord", IPv4: "192.0.2.10", Name: "alias.fixture.test"}
	omit := Record{ID: "retain", Type: "host", IPv4: "192.0.2.12", MAC: "02:00:00:00:00:02", Name: "retain", PublishDNS: new(true)}
	owned := func(r Record) BaselineRecord { return BaselineRecord{Record: r, Owned: true} }
	unowned := func(r Record) BaselineRecord { return BaselineRecord{Record: r} }
	desired := func(rows ...Record) Desired {
		return Desired{Version: 1, LocalDNSSuffix: "FIXTURE.TEST.", Records: append([]Record{}, rows...)}
	}
	baseline := func(rows ...BaselineRecord) Baseline {
		return Baseline{Version: 1, LocalDNSSuffix: fixtureSuffix, Records: append([]BaselineRecord{}, rows...)}
	}
	empty := baseline()
	base := baseline(owned(host), owned(dns), owned(omit))
	deletion := desired(moved)
	deletion.Delete = []string{"alias"}
	changedOwned := desired(moved)
	changedOwned.Delete = []string{"alias"}
	repeatBase := baseline(owned(moved), owned(omit))
	unchanged := host
	unchanged.PublishDNS = new(true)
	unchanged.Name = "CLIENT-A"
	unchanged.MAC = "02-00-00-00-00-01"
	for _, tc := range []struct {
		name    string
		d       Desired
		b       Baseline
		counts  Counts
		changes []Change
	}{
		{"create", desired(host), empty, Counts{Create: 1}, []Change{{Op: "create", ID: host.ID, After: &host}}},
		{"normalized equality", desired(unchanged), base, Counts{Unchanged: 1}, []Change{}},
		{"update and delete sorted", deletion, base, Counts{Update: 1, Delete: 1}, []Change{{Op: "delete", ID: dns.ID, Before: &dns}, {Op: "update", ID: host.ID, Before: &host, After: &moved}}},
		{"repeat with already absent delete", changedOwned, repeatBase, Counts{Unchanged: 1}, []Change{}},
		{"retained omission", desired(), base, Counts{}, []Change{}},
		{"create sorted", desired(host, dns), empty, Counts{Create: 2}, []Change{{Op: "create", ID: dns.ID, After: &dns}, {Op: "create", ID: host.ID, After: &host}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, _ := json.Marshal(tc.b)
			got, err := BuildPlan(tc.d, tc.b)
			after, _ := json.Marshal(tc.b)
			if string(before) != string(after) {
				t.Fatal("baseline changed")
			}
			if err != nil || got.Version != 1 || got.Counts != tc.counts || !reflect.DeepEqual(got.Changes, tc.changes) {
				t.Fatalf("unexpected delta: %+v, %v", got, err)
			}
		})
	}
	unownedBase := baseline(unowned(host))
	reserved := baseline()
	reserved.UnmanagedIDs = []string{host.ID}
	wrongSuffix := baseline()
	wrongSuffix.LocalDNSSuffix = "other.fixture.test"
	changedMAC := host
	changedMAC.MAC = "02:00:00:00:00:03"
	changedType := dns
	changedType.Type = "domain"
	conflictingIP := host
	conflictingIP.IPv4 = omit.IPv4
	conflictingName := dns
	conflictingName.Name = "RETAIN.FIXTURE.TEST."
	conflictUnmanaged := dns
	conflictUnmanaged.Name = "CLIENT-A.FIXTURE.TEST."
	absent := desired()
	absent.Delete = []string{host.ID}
	duplicate := desired()
	duplicate.Delete = []string{host.ID, host.ID}
	overlap := desired(host)
	overlap.Delete = []string{host.ID}
	for _, tc := range []struct {
		name string
		d    Desired
		b    Baseline
	}{
		{"no adoption", desired(host), unownedBase}, {"reserved create", desired(host), reserved},
		{"unowned delete", absent, unownedBase}, {"reserved delete", absent, reserved},
		{"duplicate deletion", duplicate, base}, {"overlap", overlap, base},
		{"different suffix", desired(host), wrongSuffix}, {"different MAC", desired(changedMAC), base},
		{"different type", desired(changedType), base},
		{"retained IP", desired(conflictingIP), base}, {"retained DNS name", desired(conflictingName), base},
		{"unowned published name", desired(conflictUnmanaged), unownedBase},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, _ := json.Marshal(tc.b)
			got, err := BuildPlan(tc.d, tc.b)
			after, _ := json.Marshal(tc.b)
			if err == nil || !reflect.DeepEqual(got, Plan{}) || string(before) != string(after) {
				t.Fatalf("expected refusal with no partial plan or baseline change: %+v, %v", got, err)
			}
		})
	}
	t.Run("coherent projection frees deleted IP", func(t *testing.T) {
		next := host
		next.ID = "new_client"
		next.MAC = "02:00:00:00:00:03"
		d := desired(next)
		d.Delete = []string{host.ID}
		got, err := BuildPlan(d, base)
		if err != nil || got.Counts != (Counts{Create: 1, Delete: 1}) {
			t.Fatalf("valid joint projection refused: %+v, %v", got, err)
		}
	})
}
