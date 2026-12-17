package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"strings"
)

// sqlitePackages counts rows in the Packages table of a SQLite database
// (RPM rpmdb.sqlite or FreeBSD pkg local.sqlite) without cgo, WASM, or write
// access to the database directory (safe for WAL databases owned by root).
func sqlitePackages(path, manager string) string {
	n, ok := sqliteTableCount(path, "Packages")
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d %s", n, manager)
}

type sqliteReader struct {
	file       *os.File
	wal        *os.File
	walOffsets map[uint32]int64
	pageSize   int
	usableSize int
	buf        []byte
}

func sqliteTableCount(path, table string) (int64, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer f.Close()

	var hdr [100]byte
	if _, err := f.ReadAt(hdr[:], 0); err != nil {
		return 0, false
	}
	if string(hdr[:16]) != "SQLite format 3\x00" {
		return 0, false
	}
	pageSize := int(binary.BigEndian.Uint16(hdr[16:18]))
	if pageSize == 1 {
		pageSize = 65536
	}
	if pageSize < 512 || pageSize > 65536 || pageSize&(pageSize-1) != 0 {
		return 0, false
	}
	usableSize := pageSize - int(hdr[20])
	if usableSize < 480 {
		return 0, false
	}

	r := &sqliteReader{
		file:       f,
		pageSize:   pageSize,
		usableSize: usableSize,
		buf:        make([]byte, pageSize),
	}
	r.loadWAL(path + "-wal")
	if r.wal != nil {
		defer r.wal.Close()
	}

	rootPage, ok := r.findTableRoot(table)
	if !ok || rootPage == 0 {
		return 0, false
	}
	return r.countTableRows(rootPage)
}

func walChecksum(s0, s1 uint32, data []byte, bigEndian bool) (uint32, uint32) {
	order := binary.ByteOrder(binary.LittleEndian)
	if bigEndian {
		order = binary.BigEndian
	}
	for i := 0; i+8 <= len(data); i += 8 {
		s0 += order.Uint32(data[i:i+4]) + s1
		s1 += order.Uint32(data[i+4:i+8]) + s0
	}
	return s0, s1
}

func (r *sqliteReader) loadWAL(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 32 {
		_ = f.Close()
		return
	}
	var wh [32]byte
	if _, err := f.ReadAt(wh[:], 0); err != nil {
		_ = f.Close()
		return
	}
	var bigEndian bool
	switch binary.BigEndian.Uint32(wh[0:4]) {
	case 0x377f0682:
		bigEndian = false
	case 0x377f0683:
		bigEndian = true
	default:
		_ = f.Close()
		return
	}
	if binary.BigEndian.Uint32(wh[4:8]) != 3007000 || int(binary.BigEndian.Uint32(wh[8:12])) != r.pageSize {
		_ = f.Close()
		return
	}
	salt1 := binary.BigEndian.Uint32(wh[16:20])
	salt2 := binary.BigEndian.Uint32(wh[20:24])
	s0, s1 := walChecksum(0, 0, wh[:24], bigEndian)
	if s0 != binary.BigEndian.Uint32(wh[24:28]) || s1 != binary.BigEndian.Uint32(wh[28:32]) {
		_ = f.Close()
		return
	}

	frameSize := int64(24 + r.pageSize)
	frame := make([]byte, frameSize)
	committed := map[uint32]int64{}
	pending := map[uint32]int64{}
	for off := int64(32); off+frameSize <= info.Size(); off += frameSize {
		if _, err := f.ReadAt(frame, off); err != nil {
			break
		}
		pageNum := binary.BigEndian.Uint32(frame[0:4])
		commitPages := binary.BigEndian.Uint32(frame[4:8])
		if pageNum == 0 || binary.BigEndian.Uint32(frame[8:12]) != salt1 || binary.BigEndian.Uint32(frame[12:16]) != salt2 {
			break
		}
		s0, s1 = walChecksum(s0, s1, frame[:8], bigEndian)
		s0, s1 = walChecksum(s0, s1, frame[24:], bigEndian)
		if s0 != binary.BigEndian.Uint32(frame[16:20]) || s1 != binary.BigEndian.Uint32(frame[20:24]) {
			break
		}
		pending[pageNum] = off + 24
		if commitPages > 0 {
			for p, pos := range pending {
				committed[p] = pos
			}
			clear(pending)
		}
	}
	if len(committed) == 0 {
		_ = f.Close()
		return
	}
	r.wal = f
	r.walOffsets = committed
}

func (r *sqliteReader) readPage(pageNum uint32) ([]byte, bool) {
	if pageNum == 0 {
		return nil, false
	}
	if pos, ok := r.walOffsets[pageNum]; ok {
		if _, err := r.wal.ReadAt(r.buf, pos); err != nil {
			return nil, false
		}
		return r.buf, true
	}
	off := int64(pageNum-1) * int64(r.pageSize)
	if _, err := r.file.ReadAt(r.buf, off); err != nil {
		return nil, false
	}
	return r.buf, true
}

func readSQLiteVarint(b []byte) (uint64, int) {
	var v uint64
	for i := 0; i < 9 && i < len(b); i++ {
		if i == 8 {
			return (v << 8) | uint64(b[i]), 9
		}
		v = (v << 7) | uint64(b[i]&0x7f)
		if b[i]&0x80 == 0 {
			return v, i + 1
		}
	}
	return 0, 0
}

func (r *sqliteReader) readLeafPayload(page []byte, cellOff int, maxBytes int) ([]byte, bool) {
	if cellOff < 0 || cellOff >= len(page) {
		return nil, false
	}
	p := page[cellOff:]
	payloadLen, n1 := readSQLiteVarint(p)
	if n1 == 0 {
		return nil, false
	}
	_, n2 := readSQLiteVarint(p[n1:])
	if n2 == 0 {
		return nil, false
	}
	bodyOff := cellOff + n1 + n2
	if payloadLen == 0 || bodyOff >= len(page) {
		return nil, false
	}

	u := uint64(r.usableSize)
	maxLocal := u - 35
	local := payloadLen
	hasOverflow := false
	if payloadLen > maxLocal {
		hasOverflow = true
		minLocal := ((u - 12) * 32 / 255) - 23
		k := minLocal + ((payloadLen - minLocal) % (u - 4))
		if k <= maxLocal {
			local = k
		} else {
			local = minLocal
		}
	}
	if uint64(bodyOff)+local > uint64(len(page)) {
		return nil, false
	}

	want := int(min(payloadLen, uint64(maxBytes)))
	out := make([]byte, 0, want)
	take := min(int(local), want)
	out = append(out, page[bodyOff:bodyOff+take]...)
	if !hasOverflow || len(out) >= want {
		return out, true
	}
	ovPtrOff := bodyOff + int(local)
	if ovPtrOff+4 > len(page) {
		return nil, false
	}
	nextPage := binary.BigEndian.Uint32(page[ovPtrOff : ovPtrOff+4])
	ovBuf := make([]byte, r.pageSize)
	seen := map[uint32]bool{}
	for len(out) < want && nextPage != 0 {
		if seen[nextPage] {
			return nil, false
		}
		seen[nextPage] = true
		var err error
		if pos, ok := r.walOffsets[nextPage]; ok {
			_, err = r.wal.ReadAt(ovBuf, pos)
		} else {
			_, err = r.file.ReadAt(ovBuf, int64(nextPage-1)*int64(r.pageSize))
		}
		if err != nil {
			return nil, false
		}
		nextPage = binary.BigEndian.Uint32(ovBuf[:4])
		chunk := min(r.usableSize-4, want-len(out))
		out = append(out, ovBuf[4:4+chunk]...)
	}
	return out, true
}

func serialTypeSize(st uint64) (int, bool) {
	switch st {
	case 0, 8, 9:
		return 0, true
	case 1:
		return 1, true
	case 2:
		return 2, true
	case 3:
		return 3, true
	case 4:
		return 4, true
	case 5:
		return 6, true
	case 6, 7:
		return 8, true
	case 10, 11:
		return 0, false
	default:
		size := (st - 12) / 2
		if size > math.MaxInt32 {
			return 0, false
		}
		return int(size), true
	}
}

func decodeSQLiteInt(st uint64, data []byte) (int64, bool) {
	switch st {
	case 8:
		return 0, true
	case 9:
		return 1, true
	case 1, 2, 3, 4, 5, 6:
		if len(data) == 0 {
			return 0, false
		}
		var v int64
		if data[0]&0x80 != 0 {
			v = -1
		}
		for _, b := range data {
			v = (v << 8) | int64(b)
		}
		return v, true
	default:
		return 0, false
	}
}

func parseSchemaRow(payload []byte) (kind, name string, rootPage uint32, ok bool) {
	hdrLen, n := readSQLiteVarint(payload)
	if n == 0 || hdrLen < uint64(n) || hdrLen > uint64(len(payload)) {
		return "", "", 0, false
	}
	var types []uint64
	for pos := n; uint64(pos) < hdrLen && len(types) < 5; {
		st, m := readSQLiteVarint(payload[pos:hdrLen])
		if m == 0 {
			return "", "", 0, false
		}
		types = append(types, st)
		pos += m
	}
	if len(types) < 4 {
		return "", "", 0, false
	}
	bodyPos := int(hdrLen)
	var cols [4][]byte
	for i := range 4 {
		sz, valid := serialTypeSize(types[i])
		if !valid || bodyPos+sz > len(payload) {
			return "", "", 0, false
		}
		cols[i] = payload[bodyPos : bodyPos+sz]
		bodyPos += sz
	}
	if types[0] < 13 || types[0]%2 == 0 || types[1] < 13 || types[1]%2 == 0 {
		return "", "", 0, false
	}
	rp, valid := decodeSQLiteInt(types[3], cols[3])
	if !valid || rp <= 0 || rp > math.MaxUint32 {
		return "", "", 0, false
	}
	return string(cols[0]), string(cols[1]), uint32(rp), true
}

func (r *sqliteReader) findTableRoot(table string) (uint32, bool) {
	stack := []uint32{1}
	visited := map[uint32]bool{}
	for len(stack) > 0 {
		pageNum := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if visited[pageNum] || len(visited) > 100000 {
			continue
		}
		visited[pageNum] = true

		page, ok := r.readPage(pageNum)
		if !ok {
			return 0, false
		}
		hdrOff := 0
		if pageNum == 1 {
			hdrOff = 100
		}
		if hdrOff+8 > len(page) {
			return 0, false
		}
		pageType := page[hdrOff]
		cellCount := int(binary.BigEndian.Uint16(page[hdrOff+3 : hdrOff+5]))
		switch pageType {
		case 0x0d:
			ptrStart := hdrOff + 8
			if ptrStart+2*cellCount > len(page) {
				return 0, false
			}
			// Copy cell offsets before readLeafPayload may touch r.buf via overflow.
			offsets := make([]int, cellCount)
			for i := range cellCount {
				offsets[i] = int(binary.BigEndian.Uint16(page[ptrStart+2*i : ptrStart+2*i+2]))
			}
			for _, off := range offsets {
				payload, ok := r.readLeafPayload(page, off, 4096)
				if !ok {
					continue
				}
				kind, name, rootPage, ok := parseSchemaRow(payload)
				if ok && kind == "table" && strings.EqualFold(name, table) {
					return rootPage, true
				}
			}
		case 0x05:
			if hdrOff+12+2*cellCount > len(page) {
				return 0, false
			}
			rightChild := binary.BigEndian.Uint32(page[hdrOff+8 : hdrOff+12])
			stack = append(stack, rightChild)
			ptrStart := hdrOff + 12
			for i := range cellCount {
				off := int(binary.BigEndian.Uint16(page[ptrStart+2*i : ptrStart+2*i+2]))
				if off+4 > len(page) {
					return 0, false
				}
				stack = append(stack, binary.BigEndian.Uint32(page[off:off+4]))
			}
		default:
			return 0, false
		}
	}
	return 0, false
}

func (r *sqliteReader) countTableRows(rootPage uint32) (int64, bool) {
	stack := []uint32{rootPage}
	visited := map[uint32]bool{}
	var total int64
	for len(stack) > 0 {
		pageNum := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if visited[pageNum] {
			continue
		}
		if len(visited) > 1000000 {
			return 0, false
		}
		visited[pageNum] = true

		page, ok := r.readPage(pageNum)
		if !ok {
			return 0, false
		}
		hdrOff := 0
		if pageNum == 1 {
			hdrOff = 100
		}
		if hdrOff+8 > len(page) {
			return 0, false
		}
		pageType := page[hdrOff]
		cellCount := int(binary.BigEndian.Uint16(page[hdrOff+3 : hdrOff+5]))
		switch pageType {
		case 0x0d:
			total += int64(cellCount)
		case 0x05:
			if hdrOff+12+2*cellCount > len(page) {
				return 0, false
			}
			stack = append(stack, binary.BigEndian.Uint32(page[hdrOff+8:hdrOff+12]))
			ptrStart := hdrOff + 12
			for i := range cellCount {
				off := int(binary.BigEndian.Uint16(page[ptrStart+2*i : ptrStart+2*i+2]))
				if off+4 > len(page) {
					return 0, false
				}
				stack = append(stack, binary.BigEndian.Uint32(page[off:off+4]))
			}
		default:
			return 0, false
		}
	}
	return total, true
}
