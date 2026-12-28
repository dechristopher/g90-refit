# Making a release

A release is a pair of files that anybody can trace back: the Version page of the radio shows the short hash of the commit that they were built from, and building that commit again gives the same bytes. All
other builds say "local" and six random digits there, for example `local 3fa9c1, from V1.81`, so that two of them can be told apart. They are for trying things out and belong to nobody but the one who built them.

## Steps

1. Raise `VERSION` in `patches/version.h`. The first public release is to be 2.0; before that, only 1.x.
2. Run all tests: `uv run --with pytest --with pytest-xdist --with unicorn --with numpy --with cryptography pytest -n 8 tests`
3. Build and try it on a radio: `uv run g90fw.py build main`, `uv run g90fw.py build head`, then the checks in `flashing.md`.
4. Bring `docs/` up to date, with `uv run g90fw.py sizes > docs/sizes.md`, and commit everything.
5. `uv run g90fw.py release`. It refuses if `patches/` or `g90fw.py` have changes that are not committed. It takes the files out of the last commit, not out of the folder, builds both units twice, and compares. The
   result is a new folder, `build/release-v2.0-8e0147c/`:

   | File | |
   |---|---|
   | `G90_MainUnit_v2.0.xgf`, `G90_DispUnit_v2.0.xgf` | the two units |
   | `SHA256SUMS` | their checksums: `shasum -a 256 -c SHA256SUMS` |
   | `RELEASE.txt` | the whole hash, the compiler, and the stock files that it is based on |

6. Flash these two files, not those of step 3, and look at System, Version: both units show the hash.
7. Tag that commit, with the hash that the folder has in its name: `git tag -s v2.0 8e0147c -m "G90 Refit 2.0"`
8. Publish the whole folder together with the tag.

## Checking one

`uv run g90fw.py info FILE.xgf` tells which commit a file says it is from. `uv run g90fw.py check FILE.xgf` builds that commit again, with the tool as it was then, and compares every byte. Another version of clang may
make other code out of the same source; `RELEASE.txt` says which one it was.

The files themselves are not in the repository: no commit can contain a file that has the hash of the same commit in it.
