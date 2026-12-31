package firmware

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
)

// What everyone can see of this project, and what everyone can try without Xiegu's firmware.

// enough bytes are so many that Xiegu's firmware and ours do not have them in common by chance. Shorter pieces do exist: "CALL SIGN EDITOR".
const enough = 24

var inHex = regexp.MustCompile(`(?i)(?:0x)?[0-9a-f]{2}(?:[\s,]{0,3}(?:0x)?[0-9a-f]{2}){23,}`)

// tracked are the files of the repository, and those that git would add to it.
func tracked(t testing.TB) []string {
	t.Helper()
	if _, err := os.Stat(here().path(".git")); err != nil {
		t.Skip("this is a copy without git")
	}
	out, err := here().Git("ls-files", "-z", "--cached", "--others", "--exclude-standard")
	check.That(t, err == nil, "%v", err)
	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
}

func TestXiegusFilesAreNotInTheRepository(t *testing.T) {
	t.Parallel()
	wrong := regexp.MustCompile(`(?i)\.xgf$|g90key|(^|/)firmware/stock/`)
	files := tracked(t)
	check.That(t, len(files) > 100, "%d files", len(files))
	for _, name := range files {
		check.That(t, !wrong.MatchString(name), "%s must not be here", name)
	}
}

// secrets are the key, and all pieces of the stock files: as they are, and decrypted.
type secrets struct {
	key    []byte
	pieces map[string]bool
}

// in says what of it is in a file, also when it is written in hex.
func (s secrets) in(data []byte) string {
	texts := [][]byte{data}
	for _, found := range inHex.FindAll(data, -1) {
		digits := regexp.MustCompile(`(?i)0x|[\s,]`).ReplaceAll(found, nil)
		if raw, err := hex.DecodeString(string(digits)); err == nil {
			texts = append(texts, raw)
		}
	}
	for _, text := range texts {
		if bytes.Contains(text, s.key) {
			return "the key"
		}
		for i := 0; i+enough <= len(text); i++ {
			if s.pieces[string(text[i:i+enough])] {
				return "a piece of the stock firmware"
			}
		}
	}
	return ""
}

func TestNothingOfXiegusFirmwareIsInTheRepository(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	key, err := here().Key()
	check.That(t, err == nil, "%v", err)
	s := secrets{key, map[string]bool{}}
	for unit := range stocks {
		for _, data := range [][]byte{stocks[unit]().File, stock(unit)} {
			for i := 0; i+enough <= len(data); i += 4 { // a copy that is a little longer has one of these
				seen := map[byte]bool{}
				for _, b := range data[i : i+enough] {
					seen[b] = true
				}
				if len(seen) > 12 { // not a row of zeros, or a table that counts
					s.pieces[string(data[i:i+enough])] = true
				}
			}
		}
	}
	image := stock(Head)[0x4000:0x4040]
	for what, text := range map[string]string{"the key": "key = " + hex.EncodeToString(key), "a piece of the stock firmware": "bytes: " + hex.EncodeToString(image)} {
		check.Equal(t, s.in([]byte(text)), what)
	}
	check.Equal(t, s.in(append([]byte("text"), image...)), "a piece of the stock firmware")
	for _, name := range tracked(t) {
		data, err := os.ReadFile(here().path(filepath.FromSlash(name)))
		if os.IsNotExist(err) { // it is deleted, but not yet in a commit
			continue
		}
		check.That(t, err == nil, "%v", err)
		is := s.in(data)
		check.That(t, is == "", "%s has %s in it", name, is)
	}
}

// The compiler says more than the tests, and it needs nothing of Xiegu's.
func TestEveryPatchCompiles(t *testing.T) {
	t.Parallel()
	for unit := range stocks {
		patches, err := here().Patches(unit)
		check.That(t, err == nil, "%v", err)
		_, err = here().compileAll(patches, unit, "local")
		check.That(t, err == nil, "%s: %v", unit, err)
	}
}
