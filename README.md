# X_git · α_2

[X_WORK](https://github.com/Bowen-Xue-ac2/x_work) · 05 / GitHub · Launch with `x_work git` or `x_git`.

A GitHub terminal for PowerShell and CMD. Run `x_git`, `x_work git`, or pick 5 in X_work.
Use `x_git --demo` for an isolated example. `x_git --help` lists commands.

## Getting around

- Home shows GitHub's contribution calendar and pinned repositories. Type `month` for a Monday-first calendar (15:16 means 16 contributions on the 15th), `week` for seven dated bars or `year` for the original heatmap. Interactive sessions remember the view. The activity radar always describes the full year.
- Use `prev` and `next` to page, `day YYYY-MM-DD` to check a date, `month YYYY-MM` to jump to a month, or `week YYYY-MM-DD` to select the end of a week. Dates follow the calendar returned by GitHub. Zero means no contributions, a dash means unavailable. Narrow windows show individual dates. `profile USER` opens another profile.
- `repo` lists accessible repositories. `repo open OWNER/REPO` reads a branch snapshot. `ls`, `cd 1`, `cd ..`, `pwd`, `find NAME`, `cat 2`, `history FILE`, `blame FILE` and `branch REF` work without cloning. `refresh` on the directory view resolves the branch again unless a draft is active.
- `search repo TEXT`, `search user LOGIN`, `grep TEXT`, `inbox`, `issue`, `pr`, `actions`, `release` and `cs` display numbered results. Use `open N` or a bare number. `issue 42` and `pr 42` refer to GitHub numbers. Use `next` and `prev` on paginated lists.
- `read N` marks a notification as read only with `--apply`. `open N` previews. `reply N TEXT`, `label N TEXT`, `approve N HEAD_SHA`, `merge N HEAD_SHA` and other remote writes also require a final `--apply`. Creating a release creates a GitHub draft. Codespaces and workflow runs can incur charges.
- `pin N` and `unpin N` manage additional local favorites. They leave GitHub profile pins intact.
- Use `--no-color` or `--json` before a command. JSON is intended for profile and list output. Interactive color follows X_work, including when NO_COLOR=1.

## Editing

Enter a repository, use `vim FILE` or `touch FILE` followed by `vim FILE`, then `diff`, `add .`, `commit -m "message"`, and `push NEW-BRANCH` to preview. `push NEW-BRANCH --apply` publishes a signed commit to a new branch. Omitting NEW-BRANCH targets the current branch. Publishing requires Git with global user.name, user.email, user.signingkey, GnuPG, GitHub write access and verified signing. GitHub must verify the signature before a branch is updated. Concurrent changes can require a new branch.

Drafts and prepared commit messages are in memory. Check `status` before closing a terminal. Use `download FILE NEW_DESTINATION` to export a file, `discard FILE` to drop one change, or `quit!` to abandon all changes. File previews and uploads support ordinary files up to 10 MiB. Long diffs may display sizes only. `clone OWNER/REPO NEW_DIRECTORY` uses the system Git credential configuration.

## Accounts

Use `login` for a hidden token prompt and OS keyring storage. Switch with `account N`. `logout` removes this client's credential or unlinks a shared credential. `X_GIT_TOKEN` overrides the saved account for the process. Do not put credentials in command arguments. Account metadata and additional pins are stored in the user config directory. Each session caches reads for one minute. GraphQL requires authentication. Inbox and Codespaces require compatible scopes. No browser session or gh process is needed for normal use.

## Development

From an X_WORK checkout, run `git submodule update --init -- x_git` at the hub root and then `Set-Location x_git`. For a standalone checkout, clone [x_git](https://github.com/Bowen-Xue-ac2/x_git) directly. Both use the same source and build commands.

Go 1.26 or newer. Run `go test ./...`, `go vet ./...`, then `go build -trimpath -o x_git.exe .`.
The console package adapts X_notion's line editor and X_mail palette. The demo transport handles requests locally. Tests use no credentials.

Before publishing a signed change, check that the committer email belongs to your GitHub account and is on the uploaded GPG key. Local GnuPG verification alone does not establish the GitHub account mapping.
