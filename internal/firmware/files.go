package firmware

import (
	"bytes"
	"crypto/aes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Unit is one of the two processors of the radio.
type Unit string

const (
	Head Unit = "head"
	Main Unit = "main"
)

// Base is where both images begin: the first 16 KB of the flash are the bootloader, which nobody here ever touches.
const Base = 0x08004000

// blockSize is how many bytes are encrypted together.
const blockSize = aes.BlockSize

// about has what is different for the two units.
type about struct {
	ram   uint32 // the end of the RAM. An image begins with it, as the first stack pointer: that tells the two apart
	limit int    // images have to end before this. Then come settings and messages (docs/findings.md)
	name  string // how the names of Xiegu's files begin, and ours
	align int    // where a patch may begin. 16 is a line of the main unit's flash cache
	folds bool   // the linker leaves out what is there already. It needs every function in a section of its own
	cpu   []string
	small []string          // or fast: how to optimize
	knows map[string]uint32 // what the compiler may call by itself
}

var units = map[Unit]about{
	Head: {ram: 0x2000C000, limit: 0x0803C800, name: "G90_DispUnit", align: 4, folds: true,
		cpu: []string{"--target=thumbv7m-none-eabi", "-mcpu=cortex-m3", "-mfloat-abi=soft"},
		// Room is short here, and small code is as fast
		small: []string{"-Oz", "-ffunction-sections", "-fdata-sections"},
		knows: map[string]uint32{"__aeabi_memcpy": 0x0801BC25}}, // Xiegu's memmove does it
	Main: {ram: 0x20030000, limit: 0x08080000, name: "G90_MainUnit", align: 16,
		cpu: []string{"--target=thumbv7em-none-eabihf", "-mcpu=cortex-m4", "-mfpu=fpv4-sp-d16", "-mfloat-abi=hard"},
		// Here is room, and the audio interrupt has no time to spare
		small: []string{"-O2"}},
}

// Limit is the address before which an image of this unit has to end.
func (u Unit) Limit() int { return units[u].limit }

// Project is a folder with patches/, firmware/stock/ and the key.
type Project struct{ Root string }

// Find looks for the project in this folder and those above it.
func Find(dir string) (Project, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Project{}, err
	}
	for at := dir; ; at = filepath.Dir(at) {
		if _, err := os.Stat(filepath.Join(at, "patches", "order.toml")); err == nil {
			return Project{at}, nil
		}
		if at == filepath.Dir(at) {
			return Project{}, fmt.Errorf("there is no patches/order.toml in %s or above it", dir)
		}
	}
}

func (p Project) path(parts ...string) string {
	return filepath.Join(append([]string{p.Root}, parts...)...)
}

// An .xgf file is the image, encrypted with AES-256 in ECB mode: every 16 bytes for themselves, without a header and without a checksum. One key
// is good for both units. As equal blocks are encrypted equally, a changed byte only changes its own 16 bytes of the file. Releases use that.

func (p Project) keyText() string {
	if text := os.Getenv("G90_KEY"); text != "" {
		return text
	}
	text, _ := os.ReadFile(p.path(".g90key"))
	return string(text)
}

// Key is the AES key, from $G90_KEY or the file .g90key.
func (p Project) Key() ([]byte, error) {
	key, err := hex.DecodeString(strings.TrimSpace(p.keyText()))
	if err != nil || len(key) != 32 {
		return nil, errors.New("no AES key: put 64 hex digits in .g90key or $G90_KEY")
	}
	return key, nil
}

func (p Project) blocks(data []byte, decrypt bool) ([]byte, error) {
	key, err := p.Key()
	if err != nil {
		return nil, err
	}
	c, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	one, out := c.Encrypt, make([]byte, len(data))
	if decrypt {
		one = c.Decrypt
	}
	for at := 0; at < len(data); at += blockSize {
		one(out[at:at+blockSize], data[at:at+blockSize])
	}
	return out, nil
}

// Decrypt makes an image of a file.
func (p Project) Decrypt(xgf []byte) ([]byte, error) {
	if len(xgf) == 0 || len(xgf)%blockSize != 0 {
		return nil, fmt.Errorf("%d bytes is not a whole number of AES blocks", len(xgf))
	}
	return p.blocks(xgf, true)
}

// Encrypt makes a file of an image.
func (p Project) Encrypt(image []byte) ([]byte, error) { return p.blocks(filled(image), false) }

// filled is the image with zeros behind it, up to a whole block.
func filled(image []byte) []byte {
	return append(bytes.Clone(image), make([]byte, (blockSize-len(image)%blockSize)%blockSize)...)
}

// UnitOf says for which unit an image is. It is also the check that something is an image at all, for example that the key was the right one.
func UnitOf(image []byte) (Unit, error) {
	if len(image) >= 8 {
		stack, reset := binary.LittleEndian.Uint32(image), binary.LittleEndian.Uint32(image[4:])
		for unit, u := range units {
			if stack == u.ram && reset&1 == 1 && Base < reset && int(reset) < Base+len(image) {
				return unit, nil
			}
		}
	}
	return "", errors.New("not a G90 V1.77b+ application image (bad vector table: wrong key or wrong file)")
}

// Sum is the SHA-256 in hex digits.
func Sum(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// StockFile is one of Xiegu's.
type StockFile struct {
	Path  string
	File  []byte
	Image []byte
}

// Name is without the folder.
func (s StockFile) Name() string { return filepath.Base(s.Path) }

// Stock finds the file of Xiegu's that these patches are made for. They name it by its SHA-256.
func (p Project) Stock(patches []Patch) (StockFile, error) {
	if len(patches) == 0 {
		return StockFile{}, errors.New("there are no patches")
	}
	for _, patch := range patches {
		if patch.Base != patches[0].Base {
			return StockFile{}, errors.New("these patches are for different units or versions; build each unit separately")
		}
	}
	paths, err := filepath.Glob(p.path("firmware", "stock", "*.xgf"))
	if err != nil {
		return StockFile{}, err
	}
	for _, path := range paths {
		file, err := os.ReadFile(path)
		if err != nil {
			return StockFile{}, err
		}
		if Sum(file) != patches[0].Base {
			continue
		}
		image, err := p.Decrypt(file)
		if err != nil {
			return StockFile{}, err
		}
		again, err := p.Encrypt(image)
		if err != nil {
			return StockFile{}, err
		}
		if unit, err := UnitOf(image); err != nil || unit != patches[0].Unit || !bytes.Equal(again, file) {
			return StockFile{}, fmt.Errorf("%s: round trip or unit check failed", filepath.Base(path))
		}
		return StockFile{path, file, image}, nil
	}
	return StockFile{}, fmt.Errorf("no stock image with sha256 %s in %s", patches[0].Base, p.path("firmware", "stock"))
}

// WriteNew never writes over a file that is there: it may be the only copy of what is on somebody's radio.
func WriteNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists", path)
	}
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
