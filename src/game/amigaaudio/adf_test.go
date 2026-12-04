package amigaaudio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func adfTestFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func adfTestChecksum(block []byte) {
	binary.BigEndian.PutUint32(block[20:], 0)
	var sum uint32
	for i := 0; i < adfSectorSize; i += 4 {
		sum += binary.BigEndian.Uint32(block[i:])
	}
	binary.BigEndian.PutUint32(block[20:], -sum)
}

func TestADFMissingAndMalformedImages(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, adfSectorSize*adfSectors)
	path := adfTestFile(t, dir, "unrelated.adf", data)
	if _, err := ReadADFBanks([]string{path}); !errors.Is(err, ErrUnrelated) {
		t.Fatalf("unrelated image: %v", err)
	}
	// A structurally plausible root points its hash chain outside the disk.
	root := data[adfRoot*adfSectorSize:]
	binary.BigEndian.PutUint32(root, 2)
	binary.BigEndian.PutUint32(root[12:], adfPointers)
	binary.BigEndian.PutUint32(root[508:], 1)
	binary.BigEndian.PutUint32(root[4*adfHashSlot("fe_snd.bin"):], adfSectors)
	adfTestChecksum(root)
	if _, err := ReadADFBanks([]string{adfTestFile(t, dir, "invalid.adf", data)}); err == nil || !strings.Contains(err.Error(), "invalid ADF sector") {
		t.Fatalf("out-of-range directory pointer: %v", err)
	}
	if _, err := ReadADFBanks([]string{path, filepath.Join(t.TempDir(), "another.adf")}); err == nil || !strings.Contains(err.Error(), "directories") {
		t.Fatalf("mixed installation directories: %v", err)
	}
}

func TestADFSuppliedVolumeFiles(t *testing.T) {
	dir := os.Getenv("GOSHIP_AMIGA_ADF_DIR")
	if dir == "" {
		t.Skip("set GOSHIP_AMIGA_ADF_DIR to a private copy of the supplied AGA ADF set")
	}
	candidates, err := filepath.Glob(filepath.Join(dir, "*.adf"))
	if err != nil || len(candidates) != 4 {
		t.Fatalf("four input volumes required, got %d: %v", len(candidates), err)
	}
	banks, err := ReadADFBanks(candidates)
	if err != nil || len(banks) != 2 {
		t.Fatalf("complete distribution: %v", err)
	}
	// Find the two required images from their own files, independent of names.
	images := map[string][]byte{}
	for _, p := range candidates {
		one := map[string][]byte{}
		if err := adfImage(p, one); err != nil {
			t.Fatal(err)
		}
		for name := range one {
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			images[name] = data
		}
	}
	if len(images) != 2 {
		t.Fatalf("required bank images: %d", len(images))
	}
	dir = t.TempDir()
	front := bytes.Clone(images["fe_snd.bin"])
	flight := bytes.Clone(images["flt_snd.bin"])
	// Change both boot sectors wholesale, alter both volume labels and
	// uppercase a root file's name. Patch the root's independent checksum.
	for i, data := range [][]byte{front, flight} {
		clear(data[:1024])
		data[0] = 0xff
		r := data[adfRoot*adfSectorSize:]
		copy(r[433:], "changed")
		adfTestChecksum(r)
		root, _ := readADFBlock(bytes.NewReader(data), adfRoot)
		name := bankNames[i]
		n, _, err := adfLookup(bytes.NewReader(data), &root, name)
		if err != nil || n == 0 {
			t.Fatalf("find %s: %v", name, err)
		}
		entry := data[n*adfSectorSize:]
		copy(entry[433:], strings.ToUpper(name))
		adfTestChecksum(entry)
		// In the supplied pair these executables occupy ordinary unrelated
		// root files. Destroy their first data sector in disposable copies.
		for _, program := range []string{"gs", "gs2.run"} {
			n, file, err := adfLookup(bytes.NewReader(data), &root, program)
			if err != nil {
				t.Fatal(err)
			}
			if n != 0 {
				at := int(file.word(77)) * adfSectorSize
				clear(data[at : at+adfSectorSize])
			}
		}
	}
	p1 := adfTestFile(t, dir, "z.ADF", front)
	p3 := adfTestFile(t, dir, "a.adf", flight)
	for _, order := range [][]string{{p1, p3}, {p3, p1}} {
		got, err := ReadADFBanks(order)
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range banks {
			if !bytes.Equal(got[name], want) {
				t.Fatalf("repacked %s differs", name)
			}
		}
	}
	if _, err := ReadADFBanks([]string{p3}); err == nil || !strings.Contains(err.Error(), "missing fe_snd.bin") {
		t.Fatalf("incomplete set: %v", err)
	}
	root, _ := readADFBlock(bytes.NewReader(front), adfRoot)
	n, entry, err := adfLookup(bytes.NewReader(front), &root, "fe_snd.bin")
	if err != nil || n == 0 {
		t.Fatalf("front bank header: %v", err)
	}
	corrupt := bytes.Clone(front)
	corrupt[int(entry.word(77))*adfSectorSize] ^= 0x80
	bad := adfTestFile(t, dir, "0-corrupt.adf", corrupt)
	if _, err := ReadADFBanks([]string{bad, p3}); err == nil || !strings.Contains(err.Error(), "unsupported ADF audio bank") {
		t.Fatalf("corrupt sample data: %v", err)
	}
	if _, err := ReadADFBanks([]string{bad, p3, p1}); err != nil {
		t.Fatalf("valid set beside corrupt image: %v", err)
	}
	for _, tc := range []struct {
		name string
		word int
		ptr  uint32
		want string
	}{
		{"duplicate-sector", 76, entry.word(77), "reused ADF data sector"},
		{"cyclic-extension", 126, n, "invalid ADF extension link"},
		{"oversized-table", 2, adfPointers + 1, "invalid ADF pointer count"},
		{"out-of-range-data", 77, adfSectors, "invalid or reused ADF data sector"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := bytes.Clone(front)
			h := data[int(n)*adfSectorSize:]
			binary.BigEndian.PutUint32(h[tc.word*4:], tc.ptr)
			adfTestChecksum(h)
			p := adfTestFile(t, dir, tc.name+".adf", data)
			if _, err := ReadADFBanks([]string{p, p3}); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("wanted %q, got %v", tc.want, err)
			}
		})
	}
}

func TestExtendedADFTrackDirectory(t *testing.T) {
	const count = 166
	const data = 12 + count*12
	image := make([]byte, data+adfSectorSize*adfSectors)
	copy(image, "UAE-1ADF")
	binary.BigEndian.PutUint16(image[10:], count)
	for i := 0; i < count; i++ {
		row := image[12+12*i:]
		if i < 160 {
			binary.BigEndian.PutUint32(row[4:], 5632)
			binary.BigEndian.PutUint32(row[8:], 45056)
		} else {
			row[3] = 1
		}
	}
	image[data+511] = 0xab
	disk, err := adfSectorsReader(bytes.NewReader(image), int64(len(image)))
	var marker [1]byte
	if err != nil {
		t.Fatal(err)
	}
	if _, err := disk.ReadAt(marker[:], 511); err != nil || marker[0] != 0xab {
		t.Fatalf("offset: %x %v", marker, err)
	}
	for _, at := range []int{8, 10, 12, 15, 19, 23, 12 + 159*12 + 4, 12 + 160*12 + 4} {
		image[at] ^= 2
		if _, err := adfSectorsReader(bytes.NewReader(image), int64(len(image))); !errors.Is(err, ErrDiskFormat) {
			t.Errorf("accepted changed track metadata at %d: %v", at, err)
		}
		image[at] ^= 2
	}
	if _, err := adfSectorsReader(bytes.NewReader(image), int64(len(image)-1)); !errors.Is(err, ErrDiskFormat) {
		t.Error("accepted a truncated extent")
	}
}
