package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// NSScreen must be queried on the process's main thread.
func init() { runtime.LockOSThread() }

func bind[T any](lib uintptr, name string) T {
	var fn T
	purego.RegisterLibFunc(&fn, lib, name)
	return fn
}

// mach/vm_statistics.h: vm_statistics64, through HOST_VM_INFO64_REV2.
// Counts passed to Mach are in 32-bit words, not bytes.
type vmStatistics struct {
	free        uint32
	_           [3]uint32
	_           [9]uint64
	_           uint32
	speculative uint32
	_           [4]uint64
	_           [2]uint32
	external    uint32
	_           uint32
	_           [2]uint64
}

func (s *system) macHardware(jobs *queryGroup) {
	const hostCPULoadInfo = 3
	hostSelf := bind[func() uint32](purego.RTLD_DEFAULT, "mach_host_self")
	host := hostSelf()
	cpuStats := bind[func(uint32, int32, *[4]uint32, *uint32) int32](purego.RTLD_DEFAULT, "host_statistics")
	readTicks := func() (int64, int64) {
		var ticks [4]uint32 // user, system, idle, nice
		count := uint32(len(ticks))
		if cpuStats(host, hostCPULoadInfo, &ticks, &count) != 0 {
			return 0, 0
		}
		return int64(ticks[0]) + int64(ticks[1]) + int64(ticks[2]) + int64(ticks[3]), int64(ticks[2])
	}
	// Take the first reading before starting the inventory workers: waiting
	// for a new thread or for framework loading would delay both samples.
	start := sample(readTicks)
	task := bind[func() uint32](purego.RTLD_DEFAULT, "mach_task_self")()
	deallocate := bind[func(uint32, uint32) int32](purego.RTLD_DEFAULT, "mach_port_deallocate")
	jobs.run(func() {
		defer deallocate(task, host)
		s.usage = start.usage(readTicks)
	})
	jobs.run(func() {
		// Take a separate send right: either probe may finish first.
		vmHost := hostSelf()
		defer deallocate(task, vmHost)
		s.macMemory(vmHost)
	})
}

func (s *system) macMemory(host uint32) {
	const hostVMInfo64 = 4
	mem, _ := unix.SysctlUint64("hw.memsize")
	s.memory = int64(mem)
	vmStats := bind[func(uint32, int32, *vmStatistics, *uint32) int32](purego.RTLD_DEFAULT, "host_statistics64")
	var vm vmStatistics
	count := uint32(unsafe.Sizeof(vm) / 4)
	if vmStats(host, hostVMInfo64, &vm, &count) == 0 && count >= uint32(unsafe.Offsetof(vm.external)/4)+1 {
		pages := int64(vm.free) - int64(vm.speculative) + int64(vm.external)
		s.availableMemory(pages * int64(os.Getpagesize()))
	}
	if s.used == nil {
		if free, err := unix.SysctlUint32("kern.memorystatus_level"); err == nil && free <= 100 {
			used := s.memory * int64(100-free) / 100
			s.used = &used
		}
	}
}

// APFS statfs reports free space shared by the container. getattrlist
// reports the data volume's own usage, packed after a 4-byte result size.
func systemDisk() diskStats {
	disk := diskUsage(dataVolume)
	if disk.total == 0 {
		return diskUsage("/")
	}
	getattrlist := bind[func(string, *unix.Attrlist, *[12]byte, uintptr, uint32) int32](purego.RTLD_DEFAULT, "getattrlist")
	attrs := unix.Attrlist{Bitmapcount: unix.ATTR_BIT_MAP_COUNT, Volattr: unix.ATTR_VOL_INFO | unix.ATTR_VOL_SPACEUSED}
	var result [12]byte
	if getattrlist(dataVolume, &attrs, &result, uintptr(len(result)), 0) == 0 && binary.NativeEndian.Uint32(result[:]) == uint32(len(result)) {
		disk.used = int64(binary.NativeEndian.Uint64(result[4:]))
	}
	return disk
}

func macProcesses() string {
	// sys/proc_info.h: proc_taskinfo.pti_threadnum follows six uint64s
	// and nine int32s. Reuse one record for the entire process table.
	type taskInfo struct {
		_       [6]uint64
		_       [9]int32
		threads int32
		_       [2]int32
	}
	const procPIDTaskInfo = 4
	list := bind[func(*int32, int32) int32](purego.RTLD_DEFAULT, "proc_listallpids")
	info := bind[func(int32, int32, uint64, *taskInfo, int32) int32](purego.RTLD_DEFAULT, "proc_pidinfo")
	n := list(nil, 0)
	if n <= 0 {
		return ""
	}
	pids := make([]int32, int(n)+64) // allow for processes created after sizing
	n = list(&pids[0], int32(len(pids)*4))
	if n <= 0 {
		return ""
	}
	var task taskInfo
	const size = int32(unsafe.Sizeof(task))
	processes, threads := 0, 0
	for _, pid := range pids[:min(int(n), len(pids))] {
		if pid <= 0 {
			continue
		}
		processes++
		if info(pid, procPIDTaskInfo, 0, &task, size) == size {
			threads += int(task.threads)
		}
	}
	return fmt.Sprintf(`{"processes":%d,"threads":%d}`, processes, threads)
}
