# Making a release

Everyone can trace a release back to its source. The Version page of the radio shows the short hash of the commit, and a second build of that commit gives the same bytes. All other builds show "local" and six random digits,
for example `local 3fa9c1, from V1.81`. Use local builds only for your own tests.

A release does not contain complete firmware files. It is one file, `G90_Refit_v2.0.json`, with the parts that are different from the stock V1.81. The encryption of the firmware files works on separate blocks of 16 bytes. A block that
Refit does not change is therefore the same in both files, and the release leaves it out. The flasher or `g90fw.py apply` combines the release with the user's stock files. Both check the input and the result with SHA-256. They do not
need the key.

## Steps

1. Change `VERSION` in `patches/version.h`.
2. Run all tests: `uv run --with pytest --with pytest-xdist --with unicorn --with numpy --with cryptography pytest -n 8 tests`, and `npm test` in `web/`.
3. Build both units with `uv run g90fw.py build main` and `uv run g90fw.py build head`. Flash them and do the checks in `flashing.md`.
4. Update `README.md` and `docs/`. Use `uv run g90fw.py sizes > docs/sizes.md` for the sizes, `docs/maps.py` for the memory maps and `patches.md`, `docs/pictures.py` for the pictures, and `docs/films.py` for the films on the page. Commit everything.
5. Run `uv run g90fw.py release`. The command stops if `patches/` or `g90fw.py` have changes that are not committed. It builds both units twice from the last commit and compares the results. Then it makes a new folder,
   for example `build/release-v2.0-8e0147c/`:

   | File | Contents |
   |---|---|
   | `G90_Refit_v2.0.json` | The release |
   | `SHA256SUMS` | The checksums. Check them with `shasum -a 256 -c SHA256SUMS` |
   | `RELEASE.txt` | The full hash, the compiler, and the stock files that the release is based on |
   | `xgf/` | The two complete firmware files for your own radio. **Do not publish them.** They contain Xiegu's firmware |

6. Test the release with the flasher. Copy the JSON file to `web/firmware/refit.json`, run `python3 -m http.server -d web`, and open http://localhost:8000. Flash both units. The Version page must show the hash for both.
7. Tag the commit with the hash from the name of the folder: `git tag -s v2.0 8e0147c -m "G90 Refit 2.0"`. Push the tag.
8. Make a GitHub release for the tag, with the JSON file, `SHA256SUMS` and `RELEASE.txt`. This starts `.github/workflows/flasher.yml`, which publishes the flasher with this release on GitHub Pages.

## Checking a release

`uv run g90fw.py info FILE.xgf` shows which commit a file was built from. `uv run g90fw.py check FILE.xgf` builds that commit again with the build tool of that time and compares every byte. A different version of clang can
give different code from the same source. `RELEASE.txt` shows which version was used. To check a published release, make the two firmware files with `apply` first.

The repository does not contain these files, because a commit cannot contain a file with its own hash.
