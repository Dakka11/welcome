//go:build darwin

package main

import (
	"encoding/binary"
	"testing"
)

func TestClockMHz(t *testing.T) {
	// Little-endian (frequency, voltage) pairs: 3.49 GHz in Hz and 2.40 GHz in Hz.
	hz := make([]byte, 16)
	binary.LittleEndian.PutUint32(hz[0:4], 2400000000)
	binary.LittleEndian.PutUint32(hz[8:12], 3490000000)
	if got := clockMHz(hz); got != 3490 {
		t.Errorf("Hz clockMHz = %d, want 3490", got)
	}
	// kHz values.
	khz := make([]byte, 8)
	binary.LittleEndian.PutUint32(khz[0:4], 1400000)
	if got := clockMHz(khz); got != 1400 {
		t.Errorf("kHz clockMHz = %d, want 1400", got)
	}
	if got := clockMHz([]byte{1, 2, 3}); got != 0 {
		t.Errorf("short slice clockMHz = %d, want 0", got)
	}
}

func TestDarwinNetworkPortsMedium(t *testing.T) {
	ports := networkPorts{
		primary: "en5",
		media:   map[string]string{"en0": ethernet, "en5": ethernet, "en1": wifi},
	}
	if ports.medium("en0") != ethernet || ports.medium("en5") != ethernet || ports.medium("en1") != wifi || ports.medium("utun0") != "" {
		t.Fatalf("unexpected medium lookup: %+v", ports)
	}
}
