// Package amigaaudio prepares optional Gunship 2000 AGA audio without executing
// any original programs. Compatibility is determined from the audio banks.
package amigaaudio

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"gitlab.com/mischmasch/lhago"
)

var ErrUnsupported = errors.New("unsupported Gunship 2000 AGA archive")

var (
	ErrDiskFormat = errors.New("unsupported Amiga disk format")
	ErrECS        = errors.New("unsupported earlier ECS edition (packed flight sound bank)")
	ErrDemo       = errors.New("unsupported Amiga demo edition")
	ErrInstaller  = errors.New("WHDLoad installer contains no original game sound banks")
)

// ErrUnrelated identifies media without a recognizable game audio source.
var ErrUnrelated = fmt.Errorf("%w: unrelated contents", ErrUnsupported)

type Resource struct {
	Size   int
	SHA256 string
}

// Pack v1 includes these reference identities as provenance. Only bankNames
// below are installation inputs; the executable identities describe where
// the catalogue semantics were originally established.
var resources = map[string]Resource{
	"gs":          {435840, "af3e36d77066c7240c638d7753ec112a9f489e6d0a6829371e224637bdfe4fe4"},
	"gs2.run":     {194144, "55eb1704e5435238b95155642ce31fb54e3f7302edce27bae8eeb2bc3ea4c8cd"},
	"fe_snd.bin":  {62836, "af8e8a1a0450152e93b98f954fe83fe168a054c6a5c63694671be69fd5a48119"},
	"flt_snd.bin": {183528, "d8087cecf89f81479c24b255f37801410cb035cd6e54bf19d9fd39ad7db5933d"},
}

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// The LHA reader indexes headers before returning entries. Bound that work
// separately from the compressed body sizes, including chained level-1 extensions.
type directoryReader struct {
	source       io.ReaderAt
	calls, bytes int
	scanning     bool
}

func (r *directoryReader) ReadAt(buf []byte, at int64) (int, error) {
	if r.scanning {
		r.calls++
		r.bytes += len(buf)
		if r.calls > 8192 || r.bytes > 2<<20 {
			return 0, errors.New("LHA header directory exceeds limit")
		}
	}
	return r.source.ReadAt(buf, at)
}

var bankNames = [...]string{frontPool, "flt_snd.bin"}

func validBank(name string, b []byte) bool {
	ref := resources[name]
	return len(b) == ref.Size && digest(b) == ref.SHA256
}

// ReadLHABanks returns the verified V3.32 banks under canonical names.
// Only candidate bank bodies are decompressed. Header indexing skips the
// compressed bodies of the game programs and other installation files.
func ReadLHABanks(filename string, onRecognized func()) (map[string][]byte, error) {
	info, err := os.Stat(filename)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() < 22 {
		return nil, fmt.Errorf("%w: invalid archive type or size", ErrUnsupported)
	}
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, opened) || opened.Size() != info.Size() {
		return nil, errors.New("archive changed during open")
	}
	reader := &directoryReader{source: f, scanning: true}
	a, err := lhago.NewReader(reader, info.Size())
	if err != nil {
		return nil, fmt.Errorf("read LHA directory: %w", err)
	}
	reader.scanning = false
	// Prefer a basename match regardless of distribution directory or case.
	// An otherwise renamed member can still be identified by size and digest.
	result := make(map[string][]byte, len(bankNames))
	identified := false
	var missing error
	for _, name := range bankNames {
		ref := resources[name]
		var named, sized []*lhago.File
		for _, entry := range a.File {
			base := path.Base(strings.ReplaceAll(entry.Name, "\\", "/"))
			if strings.EqualFold(base, name) {
				identified = true
				named = append(named, entry)
			} else if int64(entry.UncompressedSize) == int64(ref.Size) {
				sized = append(sized, entry)
			}
		}
		var lastError error
		decoded := 0
		for _, entry := range append(named, sized...) {
			if int64(entry.UncompressedSize) != int64(ref.Size) {
				continue
			}
			decoded++
			if decoded > 32 {
				return nil, fmt.Errorf("%w: too many candidate members for %s", ErrUnsupported, name)
			}
			b, err := readBankMember(entry, ref.Size)
			if err != nil {
				lastError = fmt.Errorf("%s: %w", entry.Name, err)
				continue
			}
			if validBank(name, b) {
				result[name] = b
				identified = true
				break
			}
		}
		if result[name] == nil && missing == nil {
			missing = fmt.Errorf("%w: missing or damaged %s", ErrUnsupported, name)
			if lastError != nil {
				missing = fmt.Errorf("%w: %v", missing, lastError)
			}
		}
	}
	if !identified {
		var slave, installer, demo bool
		for _, entry := range a.File {
			member := strings.ToLower(strings.ReplaceAll(entry.Name, "\\", "/"))
			base := path.Base(member)
			for _, part := range strings.Split(member, "/") {
				demo = demo || part == "gunship2000-demo"
			}
			slave = slave || gunshipSlave(base)
			installer = installer || base == "install"
		}
		if demo {
			return nil, ErrDemo
		}
		if slave && installer {
			return nil, ErrInstaller
		}
		return nil, ErrUnrelated
	}
	if missing != nil {
		return nil, missing
	}
	if onRecognized != nil {
		onRecognized()
	}
	return result, nil
}

func readBankMember(entry *lhago.File, size int) ([]byte, error) {
	if !entry.HasCRC || (entry.Method != lhago.MethodLH5 && entry.Method != lhago.MethodLH0) || entry.CompressedSize > 2<<20 {
		return nil, errors.New("unsupported LHA method, extent or missing CRC")
	}
	member, err := entry.Open()
	if err != nil {
		return nil, err
	}
	// Permit one extra byte so the reader reaches its CRC check at EOF.
	b, err := io.ReadAll(io.LimitReader(member, int64(size)+1))
	closeErr := member.Close()
	if err != nil {
		return nil, err
	}
	return b, closeErr
}
