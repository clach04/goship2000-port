package amigaaudio

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
)

func gunshipSlave(base string) bool {
	return strings.HasPrefix(base, "gunship2000") && strings.HasSuffix(base, ".slave")
}

// ReadZIPBanks looks inside one WHDLoad archive without unpacking it. Only
// named, size-matched sound banks are inflated; the executable is immaterial.
func ReadZIPBanks(filename string, onRecognized func()) (map[string][]byte, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, ErrUnrelated // An outer ZIP name alone does not identify this game.
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	// ZIP is also a common unrelated installation container. Until an
	// internal game marker is positively identified, ignore it quietly.
	if !info.Mode().IsRegular() || info.Size() > 32<<20 {
		return nil, ErrUnrelated
	}
	r := &directoryReader{source: f, scanning: true}
	z, err := zip.NewReader(r, info.Size())
	if err != nil || len(z.File) > 4096 {
		return nil, ErrUnrelated
	}
	r.scanning = false
	banks := make(map[string][]byte, 2)
	slave, packedFlight := false, false
	var namedFront, namedFlight bool
	attempts := 0
	var readErr error
	for _, entry := range z.File {
		name := strings.ToLower(path.Base(strings.ReplaceAll(entry.Name, "\\", "/")))
		slave = slave || gunshipSlave(name)
		packedFlight = packedFlight || name == "crn_flt_snd.bin"
		if name != frontPool && name != "flt_snd.bin" || banks[name] != nil {
			continue
		}
		namedFront = namedFront || name == frontPool
		namedFlight = namedFlight || name == "flt_snd.bin"
		size := resources[name].Size
		if entry.UncompressedSize64 != uint64(size) || entry.CompressedSize64 > 2<<20 {
			continue
		}
		attempts++
		if attempts > 64 {
			readErr = errors.New("too many ZIP bank candidates")
			continue
		}
		rc, err := entry.Open()
		if err != nil {
			readErr = err
			continue
		}
		b, err := io.ReadAll(io.LimitReader(rc, int64(size)+1))
		err = errors.Join(err, rc.Close())
		if err != nil {
			readErr = fmt.Errorf("read ZIP sound bank %s: %w", name, err)
			continue
		}
		if !validBank(name, b) {
			readErr = fmt.Errorf("incompatible ZIP sound bank %s", name)
			continue
		}
		banks[name] = b
	}
	if !slave && len(banks) == 0 && !(namedFront && (namedFlight || packedFlight)) {
		return nil, ErrUnrelated
	}
	for _, name := range bankNames {
		if banks[name] == nil {
			if name == "flt_snd.bin" && packedFlight {
				return nil, ErrECS
			}
			return nil, errors.Join(fmt.Errorf("%w: missing or damaged %s", ErrUnsupported, name), readErr)
		}
	}
	if onRecognized != nil {
		onRecognized()
	}
	return banks, nil
}
