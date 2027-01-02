package firmware

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// A release has nothing of Xiegu's firmware in it. Each block of 16 bytes is encrypted for itself, so one that we have not changed is the same in
// Xiegu's file and in ours. A release is a JSON file with the others, and whoever has stock V1.81 can put the two together, without the key. The
// page that flashes does the same (web/js/refit.js), so a change of the format has to be made there, too. How one is made: docs/releasing.md
//
// So that everybody can find out what is in their radio, a release has the hash of its commit in it, and Check() builds that commit again. That only
// works if the same sources always make the same bytes: do not let the date, a path or the order of a map into an image.

// Release is that JSON file.
type Release struct {
	Format  int          `json:"format"`
	Name    string       `json:"name"`
	Version string       `json:"version"`
	Stock   string       `json:"stock"`
	Source  string       `json:"source"`
	Units   ReleaseUnits `json:"units"`
	Flashed *Flashed     `json:"flashed,omitempty"` // not in those up to V1.160
}

// ReleaseUnits always come in this order.
type ReleaseUnits struct {
	Main *ReleaseUnit `json:"main,omitempty"`
	Head *ReleaseUnit `json:"head,omitempty"`
}

func (u ReleaseUnits) all() map[Unit]*ReleaseUnit {
	out := map[Unit]*ReleaseUnit{}
	if u.Main != nil {
		out[Main] = u.Main
	}
	if u.Head != nil {
		out[Head] = u.Head
	}
	return out
}

// ReleaseUnit is one file.
type ReleaseUnit struct {
	Stock   FileInfo `json:"stock"`
	Refit   FileInfo `json:"refit"`
	Changes []Run    `json:"changes"`
}

// FileInfo is what a release says about a file.
type FileInfo struct {
	Name   string `json:"name"`
	Size   int    `json:"size"`
	SHA256 string `json:"sha256"`
}

// Run is some blocks in a row that are different: [where, bytes in base64].
type Run struct {
	At   int
	Data []byte
}

func (r Run) MarshalJSON() ([]byte, error) { return json.Marshal([]any{r.At, r.Data}) }

func (r *Run) UnmarshalJSON(text []byte) error { return json.Unmarshal(text, &[]any{&r.At, &r.Data}) }

func infoOf(name string, data []byte) FileInfo { return FileInfo{name, len(data), Sum(data)} }

// changes are the runs of blocks in which now is another file than old, and what comes after its end.
func changes(old, now []byte) []Run {
	runs := []Run{} // and not null, which the page cannot read
	for at := 0; at < len(now); at += blockSize {
		block := now[at:min(at+blockSize, len(now))]
		if at+len(block) <= len(old) && bytes.Equal(block, old[at:at+len(block)]) {
			continue
		}
		if n := len(runs); n > 0 && runs[n-1].At+len(runs[n-1].Data) == at {
			runs[n-1].Data = append(runs[n-1].Data, block...)
		} else {
			runs = append(runs, Run{at, bytes.Clone(block)})
		}
	}
	return runs
}

// NamedFile is an .xgf file of ours.
type NamedFile struct {
	Name string
	Data []byte
}

// Pack makes a release of the files of both units.
func (p Project) Pack(files map[Unit]NamedFile, source string) ([]byte, error) {
	version, err := p.Version()
	if err != nil {
		return nil, err
	}
	days, err := p.flashed()
	if err != nil {
		return nil, err
	}
	release := Release{Format: 1, Name: "G90 Refit", Version: version, Stock: "1.81", Source: source, Flashed: days}
	for unit, file := range files {
		patches, err := p.Patches(unit)
		if err != nil {
			return nil, err
		}
		stock, err := p.Stock(patches)
		if err != nil {
			return nil, err
		}
		about := &ReleaseUnit{infoOf(stock.Name(), stock.File), infoOf(file.Name, file.Data), changes(stock.File, file.Data)}
		if unit == Main {
			release.Units.Main = about
		} else {
			release.Units.Head = about
		}
	}
	text, err := json.MarshalIndent(release, "", " ")
	return append(text, '\n'), err
}

// Apply makes the file to flash out of a release and one of the stock files that it is for. Flashed.On puts the day in.
func (r Release) Apply(stock []byte) (Unit, NamedFile, error) {
	var wanted []string
	for unit, about := range r.Units.all() {
		wanted = append(wanted, about.Stock.Name)
		if Sum(stock) != about.Stock.SHA256 {
			continue
		}
		out := make([]byte, max(about.Refit.Size, len(stock)))
		copy(out, stock)
		for _, run := range about.Changes {
			if run.At < 0 || run.At+len(run.Data) > len(out) {
				return "", NamedFile{}, errors.New("a change is outside of the file; is the release damaged?")
			}
			copy(out[run.At:], run.Data)
		}
		if Sum(out) != about.Refit.SHA256 {
			return "", NamedFile{}, errors.New("the result is not what it should be; is the release damaged?")
		}
		return unit, NamedFile{about.Refit.Name, out}, nil
	}
	return "", NamedFile{}, fmt.Errorf("this is not stock V1.81. The release needs %s", strings.Join(wanted, " or "))
}

// Git runs it in the project.
func (p Project) Git(args ...string) ([]byte, error) {
	var said bytes.Buffer
	cmd := exec.Command("git", append([]string{"-C", p.Root}, args...)...)
	cmd.Stderr = &said
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(said.String()))
	}
	return out, nil
}

// sources are what a build depends on.
var sources = []string{"patches", "cmd", "internal/firmware", "go.mod", "go.sum"}

// BuildCommit builds a unit from the files of this commit and with its own copy of this tool, whatever the folder here looks like.
func (p Project) BuildCommit(commit string, unit Unit) (NamedFile, error) {
	fail := func(err error) (NamedFile, error) {
		return NamedFile{}, fmt.Errorf("commit %s does not build: %w", commit, err)
	}
	dir, err := os.MkdirTemp("", "g90")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(dir)
	tree, out := filepath.Join(dir, "tree"), filepath.Join(dir, "out")
	archive, err := p.Git(append([]string{"archive", commit}, sources...)...)
	if err != nil {
		return fail(err)
	}
	if err := unpack(archive, tree); err != nil {
		return fail(err)
	}
	if err := os.Symlink(p.path("firmware"), filepath.Join(tree, "firmware")); err != nil {
		return fail(err)
	}
	cmd := exec.Command("go", "run", "-trimpath", "./cmd/g90fw", "build", "-commit", commit, "-into", out, string(unit))
	cmd.Dir, cmd.Env = tree, append(os.Environ(), "G90_KEY="+p.keyText())
	if said, err := cmd.CombinedOutput(); err != nil {
		return fail(fmt.Errorf("%w\n%s", err, said))
	}
	made, err := filepath.Glob(filepath.Join(out, "*.xgf"))
	if err != nil || len(made) != 1 {
		return fail(fmt.Errorf("it made %d files", len(made)))
	}
	data, err := os.ReadFile(made[0])
	return NamedFile{filepath.Base(made[0]), data}, err
}

func unpack(archive []byte, dir string) error {
	for files := tar.NewReader(bytes.NewReader(archive)); ; {
		file, err := files.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if !filepath.IsLocal(file.Name) {
			return fmt.Errorf("%s is outside of the archive", file.Name)
		}
		path := filepath.Join(dir, file.Name)
		switch file.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(path, 0o755)
		case tar.TypeReg:
			var data []byte
			if data, err = io.ReadAll(files); err == nil {
				if err = os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
					err = os.WriteFile(path, data, 0o644)
				}
			}
		}
		if err != nil {
			return err
		}
	}
}

// MakeRelease builds both units from the last commit, twice, and writes them and the release into a new folder in build/. It returns that folder.
func (p Project) MakeRelease() (string, error) {
	changed, err := p.Git(append([]string{"status", "--porcelain", "--"}, sources...)...)
	if err != nil {
		return "", err
	}
	if len(changed) > 0 {
		return "", fmt.Errorf("a release is built from a commit, and these are not in one yet:\n%s", changed)
	}
	hash, err := p.Git("rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	short, err := p.Git("rev-parse", "--short=7", "HEAD")
	if err != nil {
		return "", err
	}
	version, err := p.Version()
	if err != nil {
		return "", err
	}
	commit := strings.TrimSpace(string(short))
	folder := p.path("build", "release-v"+version+"-"+commit)
	if _, err := os.Stat(folder); err == nil {
		return "", fmt.Errorf("%s already exists", folder)
	}
	compiler, err := CompilerVersion()
	if err != nil {
		return "", err
	}
	about := fmt.Sprintf("G90 Refit %s, commit %sCompiler: %s\nStock files:\n", version, hash, compiler)
	made := map[Unit]NamedFile{}
	for _, unit := range []Unit{Main, Head} {
		first, err := p.BuildCommit(commit, unit)
		if err != nil {
			return "", err
		}
		second, err := p.BuildCommit(commit, unit)
		if err != nil {
			return "", err
		}
		if !bytes.Equal(first.Data, second.Data) {
			return "", errors.New("two builds of the same commit are different")
		}
		made[unit] = first
		patches, err := p.Patches(unit)
		if err != nil {
			return "", err
		}
		stock, err := p.Stock(patches)
		if err != nil {
			return "", err
		}
		about += fmt.Sprintf("  %s, sha256 %s\n", stock.Name(), Sum(stock.File))
	}
	about += "Check it with: go run ./cmd/g90fw check FILE.xgf\n"
	text, err := p.Pack(made, commit)
	if err != nil {
		return "", err
	}
	files := []NamedFile{{"G90_Refit_v" + version + ".json", text}}
	for _, unit := range []Unit{Main, Head} { // these are for our own radio: most of what is in them is Xiegu's
		files = append(files, NamedFile{"xgf/" + made[unit].Name, made[unit].Data})
	}
	var sums string
	for _, f := range files {
		sums += fmt.Sprintf("%s  %s\n", Sum(f.Data), f.Name)
	}
	if err := os.MkdirAll(filepath.Join(folder, "xgf"), 0o755); err != nil {
		return "", err
	}
	for _, f := range append(files, NamedFile{"SHA256SUMS", []byte(sums)}, NamedFile{"RELEASE.txt", []byte(about)}) {
		if err := WriteNew(filepath.Join(folder, f.Name), f.Data); err != nil {
			return "", err
		}
	}
	return folder, nil
}

// Check says whether building the commit of this file again gives the same file, and what there is to say about it. The day in it does not count.
func (p Project) Check(xgf []byte) (bool, string, error) {
	image, err := p.Decrypt(xgf)
	if err != nil {
		return false, "", err
	}
	unit, err := UnitOf(image)
	if err != nil {
		return false, "", err
	}
	source := SourceOf(image)
	if source == "" {
		return false, "no release. Its source is not known", nil
	}
	if strings.HasPrefix(source, "local") {
		return false, "no release. Its source is " + source, nil
	}
	again, err := p.BuildCommit(source, unit)
	if err != nil {
		return false, "", err
	}
	built, err := p.Encrypt(asBuilt(image))
	if err != nil {
		return false, "", err
	}
	if !bytes.Equal(again.Data, built) {
		return false, "NOT what comes out of commit " + source + " (or by another compiler? See RELEASE.txt)", nil
	}
	return true, "the same as commit " + source, nil
}
