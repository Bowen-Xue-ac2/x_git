# X_git · X_WORK β

[X_WORK](https://github.com/Bowen-Xue-ac2/x_work) · 05 / GitHub · Launch with `x_work git` or `x_git`.

A GitHub terminal for PowerShell and CMD. Run `x_git`, `x_work git`, or pick 5 in X_work.
Use `x_git --demo` for an isolated example. `x_git --help` shows grouped command examples, including the flags and the list each command expects.

The X_WORK β prompt includes a Todoist panel. Run `todo 1` to tag a listed repository item or `todo .` where a current item is available. Add an optional title after the selection. The task shares the title and source link with Todoist, without posting a GitHub comment. Use `todo list`, `todo done T01`, `todo undo` or `todo sync`. For this local beta, use the Hub's `windows\build-beta.ps1` to link the local shared module.

## Finding a command

From PowerShell or CMD, look up a command without signing in.

```powershell
x_git --help
x_git --help pr
x_git --help cs ssh
x_git ci --help
```

At the `x_git` prompt, use `help`, `help edit` or `? review`. Help preserves the current list, so you can look up an action and still use its row number. To practice offline, start `x_git --demo` and enter these lines in order.

```text
pr
help pr
read 01
ci 01
cs
cs ssh 01
q
```

The last Codespaces command only previews the connection. Remote actions require a final `--apply`. Local actions such as downloading a file or discarding a draft take effect immediately.

## Getting around

- Home shows GitHub's contribution calendar and pinned repositories. Type `month` for a Monday-first calendar (15:16 means 16 contributions on the 15th), `week` for seven dated bars or `year` for the original heatmap. Interactive sessions remember the view. The activity radar always describes the full year.
- Use `prev` and `next` to page, `day YYYY-MM-DD` to check a date, `month YYYY-MM` to jump to a month, or `week YYYY-MM-DD` to select the end of a week. Dates follow the calendar returned by GitHub. Zero means no contributions, a dash means unavailable. Narrow windows show individual dates. `profile USER` opens another profile.
- `repo` lists accessible repositories. `repo open OWNER/REPO` reads a branch snapshot. `ls`, `cd 1`, `cd ..`, `pwd`, `find NAME`, `cat 2`, `history FILE`, `blame FILE` and `branch REF` work without cloning. `refresh` on the directory view resolves the branch again unless a draft is active.
- `search repo TEXT`, `search user LOGIN`, `grep TEXT`, `inbox`, `issue`, `pr`, `actions`, `release` and `cs` display numbered results. Use `open N` or a bare number. Inside a repository, `issue 42` and `pr 42` refer to GitHub numbers. Use `next` and `prev` on paginated lists.
- `read N` marks a notification as read only with `--apply`. `open N` previews. `reply N TEXT`, `label N TEXT`, `approve N HEAD_SHA`, `merge N HEAD_SHA` and other remote writes also require a final `--apply`. Creating a release creates a GitHub draft. Codespaces and workflow runs can incur charges.
- `sync` reads GitHub profile pins and previews pending edits. Use `pin N --local` and `unpin N --local` for device-only favorites.
- Use `--no-color` or `--json` before a command. JSON is intended for profile and list output. Interactive color follows X_work, including when NO_COLOR=1.

## Recent activity

Type `act` (or `activity`) to see your own GitHub events grouped by local date, newest first. Use `filter` to list available values or press Tab after a filter key. Filters stack across commands. Commas match alternatives within a field.

```text
act
filter org octo-org repo octo-org/app
filter type pr,review,comment time 7d
filter sort asc
open 01
act back
filter time 2026-12-01..2026-12-07
filter org all
filter reset
```

Use `open N` for a comment, PR, issue, push head commit or event details. Use `read N` for the related conversation. `next` and `prev` page through matches. `refresh` fetches events again with the same filters. `act back` restores the previous activity page. Filters stay in this session and clear on account changes.

Time ranges include both local dates. Choose `today`, `7d`, `14d`, `30d`, a single date or two dates separated by `..`. The [GitHub Events API](https://docs.github.com/en/rest/activity/events#list-events-for-the-authenticated-user) returns up to 300 events from the last 30 days. Results may lag, and private events depend on your authorization. Check the loaded timestamps before interpreting an empty result.

From PowerShell, `x_git --json act type push time 7d` returns all matching summaries. Try `x_git --demo act` without signing in.

## Local Git and GitHub

Run `x_git --help local` for examples. With Git on PATH, use these lines inside the prompt.

```text
local scan D:\code
local
local 01
local status
local sync
local gh
local here
```

- Scan trusted directories only. The scan checks the root and two levels below it, skipping links, dot directories and common build folders. Repeat on a deeper directory or a new clone as needed. Existing numbers stay assigned even when a disk goes offline. Paths, remote names and GitHub slugs live in the device's user config under `x_git/local-repos.json`. The scan makes no GitHub requests.
- `repo` marks indexed GitHub repositories with `local`. Use `local OWNER/REPO` or `local here` to select a unique checkout. For multiple clones, choose its number from `local`. This selects an x_git context without changing the parent shell's directory. `local gh 01 upstream` browses a specific remote's default branch. Without a remote name, the first GitHub remote wins, preferring origin.
- `local sync 01` previews the current branch against cached tracking refs. `local sync 01 --apply` fetches that upstream, checks again, then fast-forwards the checkout or pushes committed changes to the tracked branch. It stops for dirty trees, detached heads, missing upstreams, divergence or different fetch and push destinations. It never creates a commit or force pushes. Git uses its own configured credentials. Plain `sync` still operates on profile pins.
- For a checkout without remotes, `local publish 01 notes` previews a private repository under the signed-in GitHub account. Review your committed history before running `local publish 01 notes --apply`. This creates the repository, adds HTTPS origin and pushes the current branch with tracking. If the push fails, inspect origin and the new repository before retrying with Git.
- To move without GitHub, use `local bundle 01 ./notes.bundle`. Copy the new file to the other machine and run `git clone ./notes.bundle notes` there. It includes local branches, tags and HEAD. Uncommitted files, submodule contents, LFS payloads and Git settings need separate transfer. Keep the bundle private.

## GitHub profile pins

Since α_4, `pin` and `unpin` target the signed-in GitHub profile. Earlier local favorites stay on this device. The home screen lists GitHub pins first, then local favorites that are absent from the profile. A repository can still appear under local favorites after you unpin it on GitHub.

| At the prompt | Effect |
| --- | --- |
| `sync` | Fetch fresh profile pins and show pending additions and removals. The resulting list supplies the new row numbers. |
| `sync --check` | Check the GitHub browser account and pin picker without saving. |
| `pin 01` / `unpin 01` | Queue a change by repository row. Successive edits keep the original row numbers until you refresh the list. |
| `sync --apply` | Save the queued selection, then verify repository identities and order against GitHub. |
| `unpin 01 --apply` | Apply one change immediately when no edits are already pending. The same works for `pin`. |
| `sync --discard` | Clear the local plan and reload GitHub. |

Use a full repository name instead of a number in separate shell invocations. Pending edits persist in a per-account plan on the current device. Run `sync` on your other device after saving. If another device has changed your profile, inspect the current list and use `sync --discard` before restaging. These commands manage profile pins only. They never push or pull a Git working tree.

Reading uses the GitHub API. Saving uses the [GitHub pin picker](https://docs.github.com/en/account-and-profile/how-tos/profile-customization/pinning-items-to-your-profile) in an existing ego-browser session signed in to the same account. Install `ego-browser` on PATH for browser checks and writes. Only eligible public repositories are available. GitHub allows six pins. For a profile containing a gist, use GitHub's picker directly. If the UI changes or a save cannot be confirmed, check GitHub before retrying.

## Conversations and checks

On the home PR list, use `01`, `open 01`, `read 01`, `cd 01` or `pr 01` to read the first result. At home, `pr #3` looks for that GitHub number in the current list and shows choices if several repositories match. Inside a repository, `pr 3` still uses the GitHub number. The same selection rules apply to issues.

The reader separates the description, events, reviews and comments. Use `md README.md` or open a numbered Markdown file to render it. Use `cat` for the source.

| Command | Effect |
| --- | --- |
| `label 01 needs review` / `unlabel 01 needs review` | Add or remove one label |
| `draft 01` / `ready 01` | Convert an open PR to draft or mark it ready for review |
| `review 01` / `review request 01 @USER` | Read the discussion or request a reviewer |
| `approve 01 SHA` / `changes 01 SHA TEXT` | Review the specific commit shown in the PR |
| `ci 01` / `ci rerun 01 CHECK_ID` | List checks or request a rerun for the current head |

Actions use list positions. Append `--apply` to submit a change. GitHub permissions and the check provider determine whether a rerun is available. Reruns may consume CI minutes.

## Codespaces

Run `cs` to select by number. `cs ssh 01` previews the operation. `cs ssh 01 --apply` connects in the current terminal using GitHub CLI and OpenSSH. The active GitHub CLI account must match x_git. A stopped instance starts on demand. On SSH exit, including a failed connection, the client attempts to stop only an instance it started. Existing running instances stay running. A manual `cs start 01 --apply` keeps the instance running until stopped or timed out.

Wait for the shutdown confirmation. If the terminal closes abruptly or the network fails, use `cs`, `cs status 01` and, if needed, `cs stop 01 --apply`. Running instances consume compute. Stopped instances still use storage.

## Editing

Enter a repository, use `vim FILE` or `touch FILE` followed by `vim FILE`, then `diff`, `add .`, `commit -m "message"`, and `push NEW-BRANCH` to preview. `push NEW-BRANCH --apply` publishes a signed commit to a new branch. Omitting NEW-BRANCH targets the current branch. Publishing requires Git with global user.name, user.email, user.signingkey, GnuPG, GitHub write access and verified signing. GitHub must verify the signature before a branch is updated. Concurrent changes can require a new branch.

Vim saves a local checkpoint on `:wq`. Staging and preparing a commit also save snapshots. Use `status` for the current session and `drafts` for saved versions. In a clean session, open the same account, repository, branch and revision, then enter `recover ID`. For a single Vim edit use `drafts export ID FILE` to get the text even when the branch has moved. `discard FILE` and `quit!` drop session changes but leave local recovery copies. Previews and uploads support ordinary files up to 10 MiB. Long diffs may display sizes only. `clone OWNER/REPO NEW_DIRECTORY` uses the system Git credential configuration.

## Accounts

Use `login` for a hidden token prompt and OS keyring storage. Switch with `account N`. `logout` removes this client's credential or unlinks a shared credential. `X_GIT_TOKEN` overrides the saved account for the process. Do not put credentials in command arguments. Account metadata and additional pins are stored in the user config directory. Each session caches reads for one minute. GraphQL requires authentication. Inbox and Codespaces require compatible scopes. No browser session or gh process is needed for normal use.

## Development

From an X_WORK checkout, run `git submodule update --init -- x_git` at the hub root and then `Set-Location x_git`. For a standalone checkout, clone [x_git](https://github.com/Bowen-Xue-ac2/x_git) directly. Both use the same source and build commands.

Go 1.26 or newer. Run `go test ./...`, `go vet ./...`, then `go build -trimpath -o x_git.exe .`.
The console package adapts X_notion's line editor and X_mail palette. The demo transport handles requests locally. Tests use no credentials. Run `node --test internal/cli/pin_browser.test.mjs` to exercise the pin picker with a simulated browser.

Before publishing a signed change, check that the committer email belongs to your GitHub account and is on the uploaded GPG key. Local GnuPG verification alone does not establish the GitHub account mapping.
