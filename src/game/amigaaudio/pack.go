package amigaaudio

import (
	"archive/zip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/klauspost/compress/zstd"
	"gunship2000-assets/internal/playerfile"
	"gunship2000-assets/internal/userpack"
)

const PackName = "amiga-audio.g2pak"
const formatVersion = 1

type Prepared struct {
	Manifest  Manifest
	FrontBank []byte
	FlightPCM []byte
}

// Prepare reads the two verified audio banks from an LHA.
// The destination directory is created only after the archive has matched.
func Prepare(archivePath, target string) error {
	return PrepareWithProgress(archivePath, target, nil)
}

// PrepareWithProgress signals recognition after verifying the two banks.
func PrepareWithProgress(archivePath, target string, onRecognized func()) error {
	original, err := ReadLHABanks(archivePath, onRecognized)
	if err != nil {
		return err
	}
	return PrepareBanks(original, target)
}

// PrepareBanks validates canonical fe_snd.bin and flt_snd.bin bytes before
// any edition-specific offsets are used. Acquisition and serialization are
// independent, so repacked inputs retain the original catalogue identity.
func PrepareBanks(banks map[string][]byte, target string) error {
	for _, name := range bankNames {
		if !validBank(name, banks[name]) {
			return fmt.Errorf("%w: content of %s", ErrUnsupported, name)
		}
	}
	m := Manifest{Version: formatVersion, Edition: edition, Encoding: "signed PCM8 mono", PALClock: 3546895, NTSCClock: 3579545, Resources: resources}
	m.front(banks[frontPool])
	pcm, err := m.flight(banks["flt_snd.bin"])
	if err != nil {
		return err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	encoder, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithEncoderLevel(zstd.EncoderLevelFromZstd(3)))
	if err != nil {
		return err
	}
	defer encoder.Close()
	data := userpack.Entries{"manifest.json": userpack.Value(raw)}
	data[frontPool+".zst"] = userpack.Value(encoder.EncodeAll(banks[frontPool], nil))
	data[flightPool+".zst"] = userpack.Value(encoder.EncodeAll(pcm, nil))
	dir := filepath.Dir(target)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	stage, err := userpack.Stage(dir, data)
	if err != nil {
		return err
	}
	defer os.Remove(stage)
	if err = Validate(stage); err != nil {
		return fmt.Errorf("verify prepared Amiga audio: %w", err)
	}
	entries, err := openPack(target)
	if errors.Is(err, os.ErrNotExist) {
		if err = playerfile.MoveNew(stage, target); err != nil {
			return err
		}
		return userpack.SyncDir(dir)
	}
	if err != nil {
		return ProtectedDestination(target, err)
	}
	raw, err = entries.read("manifest.json")
	entries.f.Close()
	var identity struct {
		Edition string
		Version int
	}
	if err != nil || json.Unmarshal(raw, &identity) != nil || identity.Edition != edition || identity.Version != formatVersion {
		return ProtectedDestination(target, err)
	}
	return userpack.Replace(stage, target)
}

func Validate(path string) error {
	_, err := Read(path)
	return err
}

// A plain three-entry ZIP32 matches userpack.Stage and the other prepared
// packs. Check the directory limits before asking archive/zip to allocate its
// index. All subsequent reads use the same open file, including on replacement.
type packReader struct {
	f     *os.File
	files map[string]*zip.File
}

func openPack(path string) (*packReader, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > 512<<10 || st.Size() < 22 {
		return nil, errors.New("invalid Amiga audio pack size or type")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	r, err := indexPack(f, st)
	if err != nil {
		f.Close()
	}
	return r, err
}

func indexPack(f *os.File, expected os.FileInfo) (*packReader, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(st, expected) || st.Size() != expected.Size() {
		return nil, errors.New("Amiga audio pack changed during open")
	}
	var end [22]byte
	if _, err = f.ReadAt(end[:], st.Size()-22); err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	directorySize := int64(le.Uint32(end[12:16]))
	directoryOffset := int64(le.Uint32(end[16:20]))
	if string(end[:4]) != "PK\x05\x06" || le.Uint32(end[4:8]) != 0 || le.Uint16(end[8:10]) != 3 || le.Uint16(end[10:12]) != 3 || le.Uint16(end[20:]) != 0 || directorySize > 1024 || directorySize+directoryOffset != st.Size()-22 {
		return nil, errors.New("invalid Amiga audio ZIP directory")
	}
	z, err := zip.NewReader(f, st.Size())
	if err != nil {
		return nil, err
	}
	out := &packReader{f: f, files: map[string]*zip.File{}}
	for _, v := range z.File {
		switch v.Name {
		case "manifest.json", frontPool + ".zst", flightPool + ".zst":
		default:
			return nil, fmt.Errorf("unknown Amiga audio entry %q", v.Name)
		}
		offset, err := v.DataOffset()
		if err != nil || offset < 0 || offset > directoryOffset || !v.Mode().IsRegular() || v.Method != zip.Store || v.UncompressedSize64 != v.CompressedSize64 || v.UncompressedSize64 > uint64(directoryOffset-offset) || out.files[v.Name] != nil {
			return nil, fmt.Errorf("invalid Amiga audio entry %q", v.Name)
		}
		out.files[v.Name] = v
	}
	if len(out.files) != 3 {
		return nil, errors.New("missing Amiga audio pack entry")
	}
	return out, nil
}

func (r *packReader) read(name string) ([]byte, error) {
	f, err := r.files[name].Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// Format v1 recognizes exactly one edition. The catalogue fingerprint covers
// selector aliases, phrase order, offsets, loops and control parameters,
// including in-range changes a bounds test would accept. The compact flight
// pool identity is the concatenation of the AGA.1 reference ranges excluding
// the range already in front-end instrument 10. Compression is independent.
const manifestV1SHA256 = "6d8bcb2d1b409aa47bf0ad6be772fd11d438221e8a20fa3c7575f146a42a815b"
const flightPoolSHA256 = "e3626b774f45c2a17d97b3cc3df62c89c1694d15735762583379134b0304416b"

// Read authenticates the catalogue and both decompressed payloads before
// exposing source ranges. A warm read never touches the installation archive.
func Read(path string) (*Prepared, error) {
	r, err := openPack(path)
	if err != nil {
		return nil, err
	}
	defer r.f.Close()
	manifest, err := r.read("manifest.json")
	if err != nil {
		return nil, err
	}
	if digest(manifest) != manifestV1SHA256 {
		return nil, errors.New("unrecognized or damaged Amiga audio catalogue")
	}
	var p Prepared
	if err = json.Unmarshal(manifest, &p.Manifest); err != nil {
		return nil, err
	}
	dec, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(1<<20), zstd.WithDecoderMaxWindow(1<<20), zstd.WithDecodeAllCapLimit(true))
	if err != nil {
		return nil, err
	}
	defer dec.Close()
	decode := func(name string, expected Resource) ([]byte, error) {
		compressed, err := r.read(name + ".zst")
		if err != nil {
			return nil, err
		}
		b, err := dec.DecodeAll(compressed, make([]byte, 0, expected.Size))
		if err != nil {
			return nil, err
		}
		if len(b) != expected.Size || digest(b) != expected.SHA256 {
			return nil, fmt.Errorf("Amiga audio payload differs: %s", name)
		}
		return b, nil
	}
	p.FrontBank, err = decode(frontPool, resources[frontPool])
	if err != nil {
		return nil, err
	}
	p.FlightPCM, err = decode(flightPool, Resource{180196, flightPoolSHA256})
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// DestinationError preserves an unrecognized file and makes recovery actionable.
type DestinationError struct {
	Path  string
	Cause error
}

func ProtectedDestination(path string, cause error) error {
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	return &DestinationError{Path: path, Cause: cause}
}
func (e *DestinationError) Error() string {
	return fmt.Sprintf("Amiga preparation could not recognize or validate the existing file:\n%s\nBack it up or move it aside, then select Rebuild Assets again. The file has been preserved.", e.Path)
}
func (e *DestinationError) Unwrap() error { return e.Cause }
