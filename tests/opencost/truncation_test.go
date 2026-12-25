package opencost

import (
	"bytes"
	"testing"
	"time"
)

// Encoded data that is cut off partway through, such as a file whose write was
// interrupted, should not decode as if it were complete.
func TestAllocationSetUnmarshalBinaryRejectsTruncatedData(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	window := NewClosedWindow(start, end)

	set := NewAllocationSet(start, end,
		&Allocation{
			Name:         "cluster-one/default/web-0/web",
			Properties:   &AllocationProperties{Cluster: "cluster-one", Namespace: "default", Pod: "web-0", Container: "web"},
			Window:       window,
			Start:        start,
			End:          end,
			CPUCoreHours: 12,
			CPUCost:      0.379332,
			RAMByteHours: 25769803776,
			RAMCost:      0.101688,
		},
		&Allocation{
			Name:         "cluster-one/default/worker-0/worker",
			Properties:   &AllocationProperties{Cluster: "cluster-one", Namespace: "default", Pod: "worker-0", Container: "worker"},
			Window:       window,
			Start:        start,
			End:          end,
			CPUCoreHours: 24,
			CPUCost:      0.758664,
			RAMByteHours: 51539607552,
			RAMCost:      0.203376,
		},
	)

	data, err := set.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %s", err)
	}
	if err := new(AllocationSet).UnmarshalBinary(data); err != nil {
		t.Fatalf("UnmarshalBinary rejected the complete %d bytes: %s", len(data), err)
	}

	accepted := 0
	for n := 0; n < len(data); n++ {
		if err := new(AllocationSet).UnmarshalBinary(data[:n]); err == nil {
			accepted++
		}
	}
	if accepted > 0 {
		t.Errorf("UnmarshalBinary returned no error for %d of the %d possible truncated lengths of an encoded AllocationSet", accepted, len(data))
	}

	half := data[:len(data)/2]
	if err := new(AllocationSet).UnmarshalBinaryFromReader(bytes.NewReader(half)); err == nil {
		t.Errorf("UnmarshalBinaryFromReader returned no error for the first %d of %d bytes", len(half), len(data))
	}
}
