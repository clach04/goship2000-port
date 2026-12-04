package amigaaudio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The supported AGA disk distribution uses flat double-density FFS volumes.
// Root and file metadata use big-endian longs; data sectors contain raw bytes.
const (
	adfSectorSize = 512
	adfSectors    = 1760
	adfRoot       = adfSectors / 2
	adfPointers   = 72
	adfFile       = 0xfffffffd
)

type adfBlock [adfSectorSize]byte

func (b *adfBlock) word(i int) uint32 { return binary.BigEndian.Uint32(b[i*4:]) }

func readADFBlock(r io.ReaderAt, sector uint32) (adfBlock, error) {
	var b adfBlock
	if sector < 2 || sector >= adfSectors {
		return b, fmt.Errorf("invalid ADF sector %d", sector)
	}
	_, err := r.ReadAt(b[:], int64(sector)*adfSectorSize)
	return b, err
}

func (b *adfBlock) validChecksum() bool {
	var sum uint32
	for i := 0; i < adfSectorSize/4; i++ {
		sum += b.word(i)
	}
	return sum == 0
}

func adfHashSlot(name string) int {
	h := len(name)
	for _, b := range []byte(strings.ToUpper(name)) {
		h = (13*h + int(b)) & 0x7ff
	}
	return 6 + h%adfPointers
}

// Only the requested root hash chains are needed. Neither the boot program,
// the volume label, nor any unrelated file is part of audio compatibility.
func adfLookup(r io.ReaderAt, root *adfBlock, name string) (uint32, adfBlock, error) {
	var seen [adfSectors]bool
	for n := root.word(adfHashSlot(name)); n != 0; {
		b, err := readADFBlock(r, n)
		if err != nil {
			return 0, b, err
		}
		if seen[n] || !b.validChecksum() || b.word(0) != 2 || b.word(1) != n ||
			b.word(125) != adfRoot || b[432] > 30 {
			return 0, b, fmt.Errorf("invalid ADF directory entry at sector %d", n)
		}
		seen[n] = true
		if strings.EqualFold(name, string(b[433:433+int(b[432])])) {
			if b.word(127) != adfFile {
				return 0, b, fmt.Errorf("ADF entry %s is not a regular file", name)
			}
			return n, b, nil
		}
		n = b.word(124)
	}
	return 0, adfBlock{}, nil
}

func adfReadBank(r io.ReaderAt, n uint32, table adfBlock, name string) ([]byte, error) {
	size := resources[name].Size
	if table.word(81) != uint32(size) {
		return nil, fmt.Errorf("unexpected ADF bank size %d", table.word(81))
	}
	var used [adfSectors]bool
	used[adfRoot], used[n] = true, true
	out := make([]byte, 0, size)
	header := n
	for {
		count := table.word(2)
		remaining := (size - len(out) + adfSectorSize - 1) / adfSectorSize
		if count == 0 || count > adfPointers || count > uint32(remaining) {
			return nil, fmt.Errorf("invalid ADF pointer count %d at sector %d", count, n)
		}
		for i := 0; i < int(count); i++ {
			sector := table.word(77 - i)
			if sector < 2 || sector >= adfSectors || used[sector] {
				return nil, fmt.Errorf("invalid or reused ADF data sector %d", sector)
			}
			used[sector] = true
			b, err := readADFBlock(r, sector)
			if err != nil {
				return nil, err
			}
			out = append(out, b[:min(len(b), size-len(out))]...)
		}
		n = table.word(126)
		if n == 0 {
			break
		}
		if n < 2 || n >= adfSectors || used[n] || len(out) == size {
			return nil, fmt.Errorf("invalid ADF extension link %d", n)
		}
		used[n] = true
		var err error
		table, err = readADFBlock(r, n)
		if err != nil {
			return nil, err
		}
		if !table.validChecksum() || table.word(0) != 16 || table.word(1) != n ||
			table.word(125) != header || table.word(127) != adfFile {
			return nil, fmt.Errorf("invalid ADF extension at sector %d", n)
		}
	}
	if !validBank(name, out) {
		return nil, errors.New("incomplete or unsupported ADF audio bank")
	}
	return out, nil
}

func adfImage(path string, banks map[string][]byte) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return ErrDiskFormat
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(info, opened) || info.Size() != opened.Size() {
		return errors.New("ADF changed during open")
	}
	disk, err := adfSectorsReader(f, opened.Size())
	if err != nil {
		return err
	}
	root, err := readADFBlock(disk, adfRoot)
	if err != nil {
		return err
	}
	if root.word(0) != 2 || root.word(3) != adfPointers || root.word(127) != 1 {
		return ErrUnrelated
	}
	if !root.validChecksum() {
		return errors.New("invalid ADF root checksum")
	}
	var boot [4]byte
	if _, err := disk.ReadAt(boot[:], 0); err != nil {
		return err
	}
	if string(boot[:]) == "DOS\x00" {
		// The ECS disk's *directory* names its packed bank. Its OFS data
		// layout and the demo are outside the verified FFS importer.
		if n, _, _ := adfLookup(disk, &root, "crn_flt_snd.bin"); n != 0 {
			return ErrECS
		}
		if root[432] <= 30 && strings.EqualFold(string(root[433:433+int(root[432])]), "Gunship2kDemo") {
			return ErrDemo
		}
	}
	for _, name := range bankNames {
		if banks[name] != nil {
			continue
		}
		n, header, err := adfLookup(disk, &root, name)
		if err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		data, err := adfReadBank(disk, n, header, name)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		banks[name] = data
	}
	return nil
}

// adfSectorsReader accepts plain DD sectors or UAE-1ADF decoded AmigaDOS
// tracks. Validate each metadata entry before treating the payload as a flat
// sector stream. Raw MFM, multiple revolutions and partial tracks need a decoder.
func adfSectorsReader(f io.ReaderAt, size int64) (io.ReaderAt, error) {
	const tracks = 160
	const trackBytes = adfSectorSize * 11
	var header [12]byte
	if _, err := f.ReadAt(header[:], 0); err != nil {
		return nil, ErrDiskFormat
	}
	if string(header[:8]) != "UAE-1ADF" {
		if size == tracks*trackBytes {
			return f, nil
		}
		return nil, ErrDiskFormat
	}
	count := int(binary.BigEndian.Uint16(header[10:]))
	if binary.BigEndian.Uint16(header[8:]) != 0 || count < tracks || count > 168 {
		return nil, ErrDiskFormat
	}
	offset := int64(len(header) + count*12)
	if size != offset+tracks*trackBytes {
		return nil, ErrDiskFormat
	}
	table := make([]byte, count*12)
	if _, err := f.ReadAt(table, int64(len(header))); err != nil {
		return nil, ErrDiskFormat
	}
	for i := 0; i < count; i++ {
		row := table[i*12:]
		kind := binary.BigEndian.Uint32(row)
		length := binary.BigEndian.Uint32(row[4:])
		bits := binary.BigEndian.Uint32(row[8:])
		if i >= tracks && kind <= 1 && length == 0 && bits == 0 {
			continue // Empty optional cylinders after the 80 DD cylinders.
		}
		if i >= tracks || kind != 0 || length != trackBytes || bits != trackBytes*8 {
			return nil, ErrDiskFormat
		}
	}
	return io.NewSectionReader(f, offset, tracks*trackBytes), nil
}

// ReadADFBanks locates two complete, independently authenticated audio files in
// one installation directory. The supplied distribution has no set UUID. Never
// concatenate partial files across disks or use their external names as identity.
func ReadADFBanks(paths []string) (map[string][]byte, error) {
	ordered := slices.Clone(paths)
	slices.Sort(ordered)
	var dir string
	for _, path := range ordered {
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		if dir != "" && filepath.Dir(abs) != dir {
			return nil, errors.New("ADF candidates span different installation directories")
		}
		dir = filepath.Dir(abs)
	}
	banks := make(map[string][]byte, 2)
	var firstErr error
	for _, path := range ordered {
		if err := adfImage(path, banks); err != nil && !errors.Is(err, ErrUnrelated) && (firstErr == nil || errors.Is(err, ErrECS)) {
			firstErr = fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		if len(banks) == 2 {
			return banks, nil
		}
	}
	if firstErr != nil {
		return nil, firstErr
	}
	for _, name := range bankNames {
		if len(banks) != 0 && banks[name] == nil {
			return nil, fmt.Errorf("%w: ADF set missing %s", ErrUnsupported, name)
		}
	}
	return nil, ErrUnrelated
}
