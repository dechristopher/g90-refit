# Making a release

Everyone can trace a release back to its source. The Version page of the radio shows the short hash of the commit, and a second build of that commit gives the same bytes. All other builds show "local" and six random digits,
for example `local 3fa9c1, from V1.81`. Use local builds only for your own tests.

A release does not contain complete firmware files. It is one file, `G90_Refit_v2.0.json`, with the parts that are different from the stock V1.81. The encryption of the firmware files works on separate blocks of 16 bytes. A block that
Refit does not change is therefore the same in both files, and the release leaves it out. The flasher or `g90fw apply` combines the release with the user's stock files. Both check the input and the result with SHA-256. They do not
need the key.

After the check, both put today's date into the file, and the Version page of the radio shows it. The release contains the encrypted blocks for all dates until 2057 for this. `g90fw info` shows the date in a file, and `g90fw check` ignores it.

## Steps

1. Change `VERSION` in `patches/version.h`.
2. Run all tests with `make test`. This needs a browser and Node.js. Without them, the tests of the page are skipped.
3. Build both units with `make build`. This also updates the flasher on your computer. Run `make serve`, flash both units and do the checks in `flashing.md`.
4. Update `README.md` and `docs/`, and write the text of the release in `docs/releases/`, for example `v2.0.md`. Use `make sizes` for the sizes, `make docs` for the memory maps, `patches.md` and the guide on the site, and `make pictures` for the pictures, for the films in `README.md`, and for the films and charts on the site. The README shows films. The guide and the texts of the releases show the pictures with the same names. Commit everything.
5. Run `make release`. The command stops if `patches/` or the build tool have changes that are not committed. It builds both units twice from the last commit and compares the results. Then it makes a new folder,
   for example `build/release-v2.0-8e0147c/`:

   | File | Contents |
   |---|---|
   | `G90_Refit_v2.0.json` | The release |
   | `SHA256SUMS` | The checksums. Check them with `shasum -a 256 -c SHA256SUMS` |
   | `RELEASE.txt` | The full hash, the compiler, and the stock files that the release is based on |
   | `xgf/` | The two complete firmware files for your own radio. **Do not publish them.** They contain Xiegu's firmware |

6. Test the release with the flasher. Run `make serve R=build/release-v2.0-8e0147c/G90_Refit_v2.0.json` and open http://localhost:8000. Flash both units. The Version page must show the hash for both.
7. Tag the commit with the hash from the name of the folder: `git tag -s v2.0 8e0147c -m "G90 Refit 2.0"`. Push the tag.
8. Make a GitHub release for the tag, with the JSON file, `SHA256SUMS` and `RELEASE.txt`. The text is in `docs/releases/`, and its pictures come from the tag, so they appear when the tag is there. On the website, or with [gh](https://cli.github.com):

       gh release create v2.0 --verify-tag --title "Refit 2.0 for OEM 1.81" --notes-file docs/releases/v2.0.md build/release-v2.0-8e0147c/{G90_Refit_v2.0.json,SHA256SUMS,RELEASE.txt}

   This starts `.github/workflows/site.yml`, which puts the site on Cloudflare with this release in it.

## The site

The site is at [g90refit.com](https://g90refit.com/). It is a Cloudflare Worker without a script: Cloudflare serves the files of `web/`. `worker/wrangler.toml` has the settings, `web/_headers` has the headers, and `web/.assetsignore` names the files that stay out.

`.github/workflows/site.yml` deploys it after each push to `master` that changes `web/` or `worker/`, and after each release. It runs `make check` first. A pull request or another branch never deploys.

**The site and the firmware are separate.** Push a change to the site whenever you like. The firmware on it is always `G90_Refit_v*.json` from the latest release on GitHub, and only a new release changes that. Before the site goes out, the workflow makes both firmware files from that release with the new page, and stops if a byte is wrong. Before the first release, the page says that Refit is not out yet, and one can only flash the stock firmware and other files.

`master` is what everybody sees, so its guide, pictures and maps describe the latest release. Work on the next version of the firmware on a branch, together with its documentation, and merge it when you release it. If you withdraw a release, open Actions, Site, Run workflow. The site then has the release before it.

**Statistics.** `web/js/stats.js` counts visits, clicks on links to other sites, and how each flash ended, with the Plausible server at bits.rollstone.net. It only does that at g90refit.com, so a copy on your computer or at another address sends nothing. It is the only address that the policy of the pages lets them talk to. No script comes from there. Plausible shows these events when they are goals of the site:

| Goal | Properties |
|---|---|
| `Outbound Link: Click` | `url` |
| `Flash` | `unit`: Main unit, Head unit. `firmware`: Refit, Stock, Own file. `result`: Finished, or what stopped it. The words are in `web/js/app.js` |

A flash that fails and then starts again by itself is two events. To leave out your own browser, open its console on the site and type `localStorage.plausible_ignore = true`.

To try the site with Cloudflare, use Node.js 22.12 or newer:

```
cd worker
npm ci
npm run dev                 # on your computer, with Cloudflare's headers and addresses
npx wrangler login          # once, for the next line
npm run preview             # at dev-g90-refit.ACCOUNT.workers.dev, which is public, but not for search engines
```

Both take the files as they are on your computer, with the firmware that `make build` made last. For the page alone, `make serve` is enough.

## Checking a release

`go run ./cmd/g90fw info FILE.xgf` shows which commit a file was built from. `go run ./cmd/g90fw check FILE.xgf` builds that commit again with the build tool of that time and compares every byte. A different version of clang can
give different code from the same source. `RELEASE.txt` shows which version was used. To check a published release, make the two firmware files with `apply` first.

The repository does not contain these files, because a commit cannot contain a file with its own hash.

## The repository on GitHub

This is only necessary once, after the first push:

1. **Cloudflare, g90refit.com:** the domain needs a DNS record with the proxy on. The Worker answers instead of the address in it, so that can be any, for example `192.0.2.1`. A redirect rule sends `www` to the domain without it. Turn on "Always Use HTTPS" under SSL/TLS, Edge Certificates: on a page without HTTPS, the browser does not let anybody use the USB cable.
2. **Cloudflare, API tokens:** make a token from the template "Edit Cloudflare Workers". Limit it to the account of the site and to the zone `g90refit.com`.
3. **Settings, Environments:** make the environment `site`. Under "Deployment branches and tags", choose "Selected branches and tags" and add the branch `master`. Then add the secrets `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID` to this environment, and not to the repository. GitHub only gives them to a job that runs from `master`, even if somebody changes the workflow on another branch.
4. **Settings, Secrets and variables, Actions:** add the key of the update files as `G90_KEY`, or type `gh secret set G90_KEY < .g90key`. Then `.github/workflows/tests.yml` runs all tests after each push, in three jobs at the same time, with the V1.81 files from Xiegu's website. Without the secret, it runs `make check` only. GitHub does not give the secret to a pull request from a fork. Look at the code of others before you push it to a branch here, because there it can read the key.
5. **Settings, Advanced Security:** turn on "Private vulnerability reporting". `.github/SECURITY.md` sends people there.
6. **Issues, Labels:** add `flashing`, `radio report` and `license limits`. The forms in `.github/ISSUE_TEMPLATE/` use them. GitHub leaves out a label that does not exist.
7. **Settings, Rules, Rulesets:** for the default branch, block deletions and force pushes, and require the check "Without firmware" for a pull request.
