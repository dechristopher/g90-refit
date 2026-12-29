# Making a release

A release can be traced back by anybody: the Version page of the radio shows the short hash of the commit that it was built from, and building that commit again gives the same bytes. All other builds say "local" and six
random digits there, for example `local 3fa9c1, from V1.81`, so that two of them can be told apart. They are for trying things out and belong to nobody but the one who built them.

What is published is not a firmware file but what Refit has that stock V1.81 has not: `G90_Refit_v2.0.json`. The files are encrypted in blocks of 16 bytes, each on its own, so all that Xiegu wrote and we left alone is the
same in both, and is left out. The flasher, or `g90fw.py apply`, puts it together with the stock files that the user has, and checks both ends with SHA-256. Neither needs the key.

## Steps

1. Raise `VERSION` in `patches/version.h`.
2. Run all tests: `uv run --with pytest --with pytest-xdist --with unicorn --with numpy --with cryptography pytest -n 8 tests`, and `npm test` in `web/`.
3. Build and try it on a radio: `uv run g90fw.py build main`, `uv run g90fw.py build head`, then the checks in `flashing.md`.
4. Bring `README.md` and `docs/` up to date, with `uv run g90fw.py sizes > docs/sizes.md` and new pictures (`docs/pictures.py`), and commit everything.
5. `uv run g90fw.py release`. It refuses if `patches/` or `g90fw.py` have changes that are not committed. It takes the files out of the last commit, not out of the folder, builds both units twice, and compares. The
   result is a new folder, `build/release-v2.0-8e0147c/`:

   | File | |
   |---|---|
   | `G90_Refit_v2.0.json` | the release |
   | `SHA256SUMS` | the checksums: `shasum -a 256 -c SHA256SUMS` |
   | `RELEASE.txt` | the whole hash, the compiler, and the stock files that it is based on |
   | `xgf/` | the two complete files, for your own radio. **Do not publish them.** Most of what is in them is Xiegu's |

6. Try the release with the flasher, as everybody else will: copy the JSON to `web/firmware/refit.json`, `python3 -m http.server -d web`, http://localhost:8000. Flash both units, and look at System, Version: both show the
   hash.
7. Tag that commit, with the hash that the folder has in its name: `git tag -s v2.0 8e0147c -m "G90 Refit 2.0"`, and push it.
8. Make a GitHub release for the tag with the JSON, `SHA256SUMS` and `RELEASE.txt`. That starts `.github/workflows/flasher.yml`, which puts the flasher with this release on GitHub Pages.

## Checking one

`uv run g90fw.py info FILE.xgf` tells which commit a file says it is from. `uv run g90fw.py check FILE.xgf` builds that commit again, with the tool as it was then, and compares every byte. Another version of clang may
make other code out of the same source; `RELEASE.txt` says which one it was. For a published release, make the two files with `apply` first.

None of these files are in the repository: no commit can contain a file that has the hash of the same commit in it.
