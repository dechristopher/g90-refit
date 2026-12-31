package firmware

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dechristopher/g90-refit/internal/check"
)

// Releases, in a repository made for this.

func (p Project) git(t testing.TB, args ...string) string {
	t.Helper()
	out, err := p.Git(append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false"}, args...)...)
	check.That(t, err == nil, "%v", err)
	return strings.TrimSpace(string(out))
}

func (p Project) write(name, text string) {
	must(os.MkdirAll(filepath.Dir(p.path(name)), 0o755))
	must(os.WriteFile(p.path(name), []byte(text), 0o644))
}

// repository has one commit of what is here now, or of other files.
func repository(t testing.TB, instead map[string]string) Project {
	t.Helper()
	p := Project{t.TempDir()}
	for _, name := range []string{"firmware", ".g90key"} {
		if _, err := os.Stat(here().path(name)); err == nil {
			must(os.Symlink(here().path(name), p.path(name)))
		}
	}
	for _, name := range sources {
		if info, err := os.Stat(here().path(name)); err != nil || !info.IsDir() {
			text, err := os.ReadFile(here().path(name))
			must(err)
			p.write(name, string(text))
		} else {
			must(os.CopyFS(p.path(name), os.DirFS(here().path(name))))
		}
	}
	for name, text := range instead {
		p.write(name, text)
	}
	p.git(t, "init", "-q")
	p.git(t, append([]string{"add"}, sources...)...)
	p.git(t, "commit", "-qm", "First release")
	return p
}

func TestAReleaseHasTheHashOfItsCommit(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	p := repository(t, nil)
	version, err := p.Version()
	check.That(t, err == nil, "%v", err)
	header, err := os.ReadFile(p.path("patches", "version.h"))
	check.That(t, err == nil, "%v", err)

	p.write("patches/version.h", string(header)+"\n")
	_, err = p.MakeRelease()
	check.That(t, err != nil && strings.Contains(err.Error(), "not in one yet:\n M patches/version.h"), "it says %v", err)
	p.git(t, "checkout", "patches/version.h")
	p.write("notes.txt", "not a part of the firmware")

	folder, err := p.MakeRelease()
	check.That(t, err == nil, "%v", err)
	commit := p.git(t, "rev-parse", "HEAD")
	short := commit[:7]
	check.Equal(t, folder, p.path("build", "release-v"+version+"-"+short))
	files := map[string][]byte{}
	must(filepath.WalkDir(folder, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			name, _ := filepath.Rel(folder, path)
			files[filepath.ToSlash(name)], err = os.ReadFile(path)
		}
		return err
	}))
	refit, sums, about := "G90_Refit_v"+version+".json", string(files["SHA256SUMS"]), string(files["RELEASE.txt"])
	xgf := map[Unit]string{Head: "xgf/G90_DispUnit_v" + version + ".xgf", Main: "xgf/G90_MainUnit_v" + version + ".xgf"}
	check.Equal(t, len(files), 5, "files")
	check.That(t, strings.Contains(about, commit) && strings.Contains(about, "clang"), "RELEASE.txt says %s", about)
	for _, name := range []string{refit, xgf[Head], xgf[Main]} {
		check.That(t, strings.Contains(sums, Sum(files[name])+"  "+name+"\n"), "%s is not in SHA256SUMS", name)
	}
	var r Release
	must(json.Unmarshal(files[refit], &r))
	check.Equal(t, []string{r.Source, r.Version}, []string{short, version})
	for unit, name := range xgf { // what is published makes the same files out of the stock ones
		image, err := p.Decrypt(files[name])
		check.That(t, err == nil && SourceOf(image) == short, "%s is from %s: %v", name, SourceOf(image), err)
		is, made, err := r.Apply(stocks[unit]().File)
		check.That(t, err == nil && is == unit && made.Name == filepath.Base(name) && bytes.Equal(made.Data, files[name]), "%s is another file: %v", name, err)
	}
	_, err = p.MakeRelease()
	check.That(t, err != nil && strings.Contains(err.Error(), "already exists"), "it says %v", err)

	// it can be built again, also after the next commit
	number, err := p.VersionNumber()
	check.That(t, err == nil, "%v", err)
	p.write("patches/version.h", strings.Replace(string(header), fmt.Sprintf("#define VERSION %#x", number), "#define VERSION 0x999", 1))
	p.git(t, "commit", "-qam", "Next version")
	now, err := p.Version()
	check.That(t, err == nil && now == "9.99", "it is %s, %v", now, err)
	same, said, err := p.Check(files[xgf[Head]])
	check.That(t, same && err == nil, "%s, %v", said, err)
	same, said, err = p.Check(r.Flashed.On(files[xgf[Main]], on(2026, 12, 31))) // somebody has flashed it
	check.That(t, same && err == nil, "%s, %v", said, err)
	image, err := p.Decrypt(files[xgf[Head]])
	check.That(t, err == nil, "%v", err)
	image[len(image)-20] ^= 1
	changed, err := p.Encrypt(image)
	check.That(t, err == nil, "%v", err)
	same, said, err = p.Check(changed)
	check.That(t, !same && err == nil && strings.Contains(said, "NOT what comes out"), "%s, %v", said, err)
}

// A commit whose tool makes another file each time.
func TestAReleaseNeedsTwoBuildsThatAreTheSame(t *testing.T) {
	t.Parallel()
	p := repository(t, map[string]string{"cmd/g90fw/serve.go": "package main\n", "cmd/g90fw/main.go": `package main

import (
	"os"
	"time"
)

func main() {
	into := os.Args[5] // build -commit COMMIT -into DIR
	os.Mkdir(into, 0o755)
	os.WriteFile(into+"/a.xgf", []byte(time.Now().String()), 0o644)
}
`})
	_, err := p.MakeRelease()
	check.That(t, err != nil && strings.Contains(err.Error(), "are different"), "it says %v", err)
	_, err = os.Stat(p.path("build"))
	check.That(t, os.IsNotExist(err), "it has written something")
}

// ours are both files of this version.
func ours(t testing.TB) map[Unit]NamedFile {
	t.Helper()
	files := map[Unit]NamedFile{}
	for _, unit := range []Unit{Head, Main} {
		patches, err := here().Patches(unit)
		check.That(t, err == nil, "%v", err)
		image, _, err := here().Combine(stock(unit), patches, "local 123abc")
		check.That(t, err == nil, "%v", err)
		data, err := here().Encrypt(image)
		check.That(t, err == nil, "%v", err)
		files[unit] = NamedFile{"new-" + string(unit) + ".xgf", data}
	}
	return files
}

// Only blocks of 16 bytes that are not in the stock file at that place, nor anywhere else in it.
func TestAReleaseHasNothingOfTheStockFirmware(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	files := ours(t)
	text, err := here().Pack(files, "local 123abc")
	check.That(t, err == nil, "%v", err)
	var r Release
	must(json.Unmarshal(text, &r))
	for unit, about := range r.Units.all() {
		old, inside, blocks := stocks[unit]().File, 0, map[string]bool{}
		for block := range slices.Chunk(old, blockSize) {
			blocks[string(block)] = true
		}
		for _, run := range about.Changes {
			check.That(t, run.At%blockSize == 0 && len(run.Data)%blockSize == 0 && len(run.Data) > 0, "%d bytes at %d", len(run.Data), run.At)
			for at := run.At; at < min(run.At+len(run.Data), len(old)); at += blockSize {
				check.That(t, !blocks[string(run.Data[at-run.At:][:blockSize])], "%s: the block at %d is Xiegu's", unit, at)
				inside++
			}
		}
		check.Between(t, float64(inside), 1, 0.02*float64(len(old)/blockSize), "blocks that change") // so few of them
		_, made, err := r.Apply(old)
		check.That(t, err == nil && bytes.Equal(made.Data, files[unit].Data), "%s: %v", unit, err)
	}
}

// From another folder, and without the key, as somebody has it who has only downloaded the tool.
func TestTheCommandThatNeedsNoKey(t *testing.T) {
	t.Parallel()
	check.NeedsStock(t)
	dir, files := t.TempDir(), ours(t)
	tool := filepath.Join(dir, "g90fw")
	said, err := exec.Command("go", "build", "-o", tool, "github.com/dechristopher/g90-refit/cmd/g90fw").CombinedOutput()
	check.That(t, err == nil, "%v\n%s", err, said)
	text, err := here().Pack(files, "local 123abc")
	check.That(t, err == nil, "%v", err)
	must(os.WriteFile(filepath.Join(dir, "refit.json"), text, 0o644))
	run := func(args ...string) (string, error) {
		cmd := exec.Command(tool, args...)
		cmd.Dir, cmd.Env = dir, []string{}
		said, err := cmd.CombinedOutput()
		return string(said), err
	}
	output, err := run("apply", "refit.json", stocks[Head]().Path, stocks[Main]().Path)
	check.That(t, err == nil, "%v\n%s", err, output)
	for unit, file := range files {
		made, err := os.ReadFile(filepath.Join(dir, file.Name))
		check.That(t, err == nil && bytes.Equal(made, daysOf(t).On(file.Data, time.Now())) && !bytes.Equal(made, file.Data), "%s: %v", unit, err)
		check.That(t, strings.Contains(output, "for the "+string(unit)+" unit"), "it says %s", output)
	}
	output, err = run("apply", "refit.json", "refit.json")
	check.That(t, err != nil && strings.Contains(output, "not stock V1.81"), "it says %s", output)
	for _, args := range [][]string{nil, {"nothing"}, {"info"}, {"apply", "refit.json"}} {
		_, err = run(args...)
		check.That(t, err != nil, "%v works", args)
	}
}

func TestTheListHasAllPatches(t *testing.T) {
	t.Parallel()
	order, err := here().Order()
	check.That(t, err == nil, "%v", err)
	files, err := filepath.Glob(here().path("patches", "*", "patch.toml"))
	check.That(t, err == nil, "%v", err)
	there := map[Unit][]string{}
	for _, file := range files {
		p, err := ReadPatch(filepath.Dir(file))
		check.That(t, err == nil, "%v", err)
		there[p.Unit] = append(there[p.Unit], p.Name)
	}
	check.Equal(t, len(order), 2, "units")
	for unit, names := range order {
		check.Equal(t, slices.Sorted(slices.Values(names)), slices.Sorted(slices.Values(there[unit])), "%s", unit)
	}
}
