package main

import (
	"encoding/binary"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// Apple Silicon power states are little-endian (frequency, voltage) pairs.
// CPU frequencies may use kHz while the GPU uses Hz.
func clockMHz(states []byte) int {
	var peak uint32
	for len(states) >= 8 {
		peak = max(peak, binary.LittleEndian.Uint32(states))
		states = states[8:]
	}
	switch {
	case peak >= 100000000:
		return int(peak / 1000000)
	case peak >= 100000:
		return int(peak / 1000)
	default:
		return 0
	}
}

func (s *system) macDevices() {
	io := framework("IOKit")
	if io == 0 {
		return
	}
	entry := bind[func(uint32, string) uint32](io, "IORegistryEntryFromPath")
	release := bind[func(uint32) int32](io, "IOObjectRelease")
	create := bind[func(uint32, objc.ID, uintptr, uint32) objc.ID](io, "IORegistryEntryCreateCFProperty")
	match := bind[func(uint32, uintptr) uint32](io, "IOServiceGetMatchingService")
	autorelease := objc.RegisterName("autorelease")
	property := func(id uint32, key string) objc.ID {
		return create(id, nsString(key), 0, 0).Send(autorelease)
	}
	// NSData owns the bytes until the enclosing autorelease pool drains.
	data := func(id uint32, key string) []byte {
		v := property(id, key)
		if !objc.Send[bool](v, selKind, nsClass("NSData")) {
			return nil
		}
		ptr := objc.Send[*byte](v, objc.RegisterName("bytes"))
		return unsafe.Slice(ptr, int(v.Send(objc.RegisterName("length"))))
	}
	if product := entry(0, "IODeviceTree:/product"); product != 0 {
		model, _, _ := strings.Cut(strings.TrimRight(string(data(product, "product-name")), "\x00"), " (")
		s.model = first(model, s.model)
		release(product)
	}
	pmgr := entry(0, "IODeviceTree:/arm-io/pmgr")
	if pmgr == 0 {
		byName := bind[func(string) uintptr](io, "IOServiceNameMatching")
		pmgr = match(0, byName("pmgr"))
	}
	if pmgr != 0 {
		mhz := clockMHz(data(pmgr, "voltage-states5-sram"))
		if mhz == 0 {
			mhz = clockMHz(data(pmgr, "voltage-states5"))
		}
		s.cpuMHz = max(s.cpuMHz, mhz)
		s.gpuMHz = clockMHz(data(pmgr, "voltage-states9"))
		release(pmgr)
	}
	metal := framework("Metal")
	if metal == 0 {
		return
	}
	device := bind[func() objc.ID](metal, "MTLCreateSystemDefaultDevice")()
	if device == 0 {
		return
	}
	defer device.Send(selRelease)
	s.gpu = goString(device.Send(objc.RegisterName("name")))
	if objc.Send[bool](device, objc.RegisterName("isLowPower")) || strings.HasPrefix(s.gpu, "Apple ") {
		s.gpuType = "Integrated"
	} else {
		s.gpuType = "Discrete"
	}
	byID := bind[func(uint64) uintptr](io, "IORegistryEntryIDMatching")
	if gpu := match(0, byID(uint64(device.Send(objc.RegisterName("registryID"))))); gpu != 0 {
		s.gpuCores = int(property(gpu, "gpu-core-count").Send(objc.RegisterName("integerValue")))
		release(gpu)
	}
}
