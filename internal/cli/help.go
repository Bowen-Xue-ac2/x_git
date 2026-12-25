package cli

import (
	"fmt"
	"strings"

	"github.com/Bowen-Xue-ac2/x_git/internal/console"
)

type helpExample struct{ command, description string }
type helpSection struct {
	topic, title, note string
	examples           []helpExample
}

// A command may have different meanings in different lists, e.g. read 01.
// Keep the context alongside the example for both full and focused help.
var manual = []helpSection{
	{"todo", "X_WORK β · Todoist", "Only the selected title and GitHub link are used. Supply your own title to replace it.", []helpExample{
		{"todo 01", "Tag the selected PR, issue, file, notification or repo"},
		{"todo . Check README", "Tag the current repository"},
		{"todo", "Show tasks from all clients"},
		{"todo add Check notes", "Add a standalone task"},
		{"todo done T01", "Complete a displayed task"},
		{"todo undo", "Reopen the last completed task"},
		{"todo sync", "Refresh Todoist"},
	}},
	{"local", "Local Git and GitHub", "Use trusted checkouts. N always refers to the local index. Plain sync manages profile pins.", []helpExample{
		{"local scan D:\\code", "Register Git roots through two levels"},
		{"local", "Show registered paths and remotes"},
		{"local 01", "Select checkout 01 in the prompt"},
		{"local octocat/hello", "Select a unique clone by GitHub name"},
		{"local here", "Find the open GitHub repo on disk"},
		{"local status", "Branch, cached ahead/behind and changes"},
		{"local status 01", "Check a path without switching"},
		{"local gh", "Open the mapped GitHub default branch"},
		{"local gh 01 upstream", "Open a specific GitHub remote"},
		{"local sync", "Preview using the last fetched refs"},
		{"local sync 01 --apply", "Fetch and fast-forward or push one branch"},
		{"local publish notes", "Preview a new private GitHub repo"},
		{"local publish 01 notes --apply", "Create private, add origin and push"},
		{"local bundle 01 ./notes.bundle", "Export committed history for offline Git"},
	}},
	{"start", "PowerShell or CMD", "Run these in your terminal. Put global flags before the command.", []helpExample{
		{"x_git", "Start the interactive prompt"},
		{"x_git --help", "Show all examples (-h)"},
		{"x_git --help cs", "Show one topic without signing in"},
		{"x_git pr --help", "Show PR examples with a trailing flag"},
		{"x_git --version", "Show the version (-v)"},
		{"x_git --demo", "Explore the offline sample account"},
		{"x_git --demo pr", "List sample PRs once, then exit"},
		{"x_git --json repo owned", "Print a repository list as JSON"},
		{"x_git --no-color profile octocat", "Print a profile without color"},
	}},
	{"help", "At the x_git prompt", "Use one line at a time. Tab completes commands. Quote names with spaces.", []helpExample{
		{"help", "Show the full command guide"},
		{"?", "Same as help"},
		{"help pr", "Show PR commands and review examples"},
		{"? cs ssh", "Look up one subcommand"},
		{"q", "Quit when no drafts are pending"},
		{"quit", "Same as q"},
		{"exit", "Same as q"},
		{"quit!", "Discard all in-memory drafts and exit"},
	}},
	{"account", "Accounts", "Account changes take effect locally right away.", []helpExample{
		{"auth", "Show your identity and saved accounts"},
		{"login", "Enter a token at the hidden prompt"},
		{"account", "List saved accounts"},
		{"account 02", "Switch by account number"},
		{"account octocat", "Switch by saved login"},
		{"logout", "Remove or unlink the active credential"},
	}},
	{"act activity filter", "My activity", "Local dates, newest first. GitHub returns up to 300 events in 30 days. Use Tab for values.", []helpExample{
		{"act", "Load my recent GitHub activity"},
		{"activity", "Same as act"},
		{"act type pr,review time 7d", "Show PR and review events this week (last 7 dates)"},
		{"filter", "List available values from the feed"},
		{"filter org octo-org repo octo-org/app", "Combine organization and repository"},
		{"filter type comment,push", "Match either event type"},
		{"filter time today", "Only today in local time"},
		{"filter time 2026-12-01..2026-12-07", "Include both end dates"},
		{"filter sort asc", "Oldest first (desc for newest)"},
		{"filter org all", "Clear one filter"},
		{"filter reset", "Clear filters and restore newest first"},
		{"open 01", "Read the selected event or commit"},
		{"read 01", "Open its full issue or PR conversation"},
		{"act back", "Restore the filtered page after opening an event"},
	}},
	{"profile", "Profiles and contributions", "Pick dates within the displayed GitHub year. Use prev or next to move.", []helpExample{
		{"home", "Return to your home and pins"},
		{"profile", "Show your own profile"},
		{"profile octocat", "Show another user's profile"},
		{"heatmap", "Show the profile with its saved chart"},
		{"radar", "Show the profile and activity radar"},
		{"month", "Show the latest month"},
		{"month 2026-11", "Jump to a calendar month"},
		{"week", "Show the latest seven dates"},
		{"week 2026-11-15", "End a week on this date"},
		{"day 2026-11-12", "Read one contribution count"},
		{"year", "Show the year heatmap"},
	}},
	{"repo", "Repositories", "Open a repository to browse its remote files. Clone only for a local copy.", []helpExample{
		{"repo", "From a PR or issue, open its repository. At home, list repositories"},
		{"repo 01", "Jump from a row in Inbox, activity or search to its repository"},
		{"code", "Open the current repository root"},
		{"cd repo", "Go from a discussion to Code, then cd .. to go back"},
		{"open https://github.com/cli/cli/pull/42", "Open a GitHub page inside the terminal, or paste its URL directly"},
		{"open cli/cli#42", "Open an issue or pull request by reference"},
		{"links", "List this page's internal links"},
		{"cd L1", "Follow the first internal link. Use cd L then Tab to cycle links"},
		{"cd repo 01", "Jump to the repository of row 01"},
		{"cd pr", "Open Pull requests in this repository"},
		{"cd issue", "Open Issues in this repository"},
		{"cd #42", "Open discussion 42 in the current repository"},
		{"cd cli/cli#42", "Open a cross-repository reference"},
		{"cd https://github.com/cli/cli", "Navigate to a GitHub URL inside x_git"},
		{"link 1", "Follow [L1] in a description, comment or Markdown file"},
		{"open https://github.com/cli/cli/blob/trunk/README.md#L5-L10", "Read a file at the linked lines"},
		{"repo all", "Include every visibility"},
		{"repo owned", "List repositories you own"},
		{"repo private", "Only private repositories"},
		{"repo public", "Only public repositories"},
		{"repo org cli", "List an organization's repositories"},
		{"repo octocat", "List a user's public repositories"},
		{"repo open Bowen-Xue-ac2/x_git", "Open the default branch"},
		{"repo Bowen-Xue-ac2/x_mail", "Open a linked repository directly"},
		{"repo new notes", "Preview a private repository"},
		{"repo new notes public", "Preview a public repository"},
		{"repo fork octocat/Hello-World", "Preview a fork"},
		{"clone ./my-copy", "Clone this repo into a new folder"},
		{"clone cli/cli ./cli-copy", "Clone a named repo using local Git"},
	}},
	{"stars", "GitHub stars", "Run repo first. Replace 01 with the row you want.", []helpExample{
		{"stars", "List your GitHub stars"},
		{"star 01", "Preview starring a repository"},
		{"unstar 01", "Preview removing a star"},
	}},
	{"pin unpin sync", "GitHub profile pins", "Use a repo row or OWNER/REPO. Saving requires ego-browser signed in to GitHub.", []helpExample{
		{"sync", "Pull live pins and preview pending changes"},
		{"pin 01", "Stage a profile pin from a repo list"},
		{"unpin 01", "Stage removal from your profile"},
		{"pin cli/cli --apply", "Pin and verify immediately if eligible"},
		{"unpin cli/cli --apply", "Remove and verify one profile pin"},
		{"sync --apply", "Save the plan and verify on GitHub"},
		{"sync --check", "Check the browser without saving"},
		{"sync --discard", "Drop the plan and reload live pins"},
		{"pin 01 --local", "Save only a local favorite"},
		{"unpin 01 --local", "Remove only a local favorite"},
	}},
	{"open", "Lists and navigation", "Numbers refer to the current list. A new list can change row numbers.", []helpExample{
		{"01", "Open the first result"},
		{"open 01", "Open a row or inspect its details"},
		{"open cli/cli", "Open a repository by full name"},
		{"next", "Next list page, week or month"},
		{"prev", "Previous page, week or month"},
		{"refresh", "Reload the current listing or chart"},
		{"pwd", "Print the remote path and branch"},
		{"ls", "List this directory"},
		{"tree", "List descendants recursively"},
		{"find README", "Find paths under this directory"},
		{"cd 01", "Enter a folder or repo, or read a thread"},
		{"cd internal/cli", "Enter a relative directory"},
		{"cd /internal", "Start at the repository root"},
		{"cd ..", "Go up one level"},
		{"..", "Same as cd .."},
		{"cd -", "Return to the previous location"},
		{"cd /", "Return home"},
		{"/", "Return home when used alone"},
	}},
	{"files", "Reading files", "Open a repo first. Use a file row or a path relative to the current folder.", []helpExample{
		{"cat README.md", "Read source with syntax highlighting"},
		{"cat 03", "Read file row 03"},
		{"md README.md", "Render Markdown in the terminal"},
		{"read 03", "Open a file or render its Markdown"},
		{"raw main.go", "Print source without highlighting"},
		{"head main.go", "Read the first ten lines"},
		{"tail main.go", "Read the last ten lines"},
		{"download README.md ./copy.md", "Write a new local file"},
		{"blame main.go", "Trace lines to their commits"},
	}},
	{"history", "Branches and history", "These commands use the open repository.", []helpExample{
		{"branch", "List branches"},
		{"branch main", "Switch to a branch snapshot"},
		{"log", "List commits at this revision"},
		{"log main.go", "List commits for one file"},
		{"history README.md", "Same file history as log"},
		{"diff main...feature", "Compare two remote revisions"},
	}},
	{"search", "Search", "Use GitHub search qualifiers to narrow the results.", []helpExample{
		{"search terminal", "Search repositories"},
		{"/ terminal", "Short form of repository search"},
		{"search repo terminal language:go", "Filter repositories by language"},
		{"search user octocat", "Find users"},
		{"search code Println repo:cli/cli", "Search indexed code"},
		{"search issue crash is:open", "Find open issues"},
		{"search pr docs author:@me", "Find your pull requests"},
		{"search commit regression", "Search commits"},
		{"grep codespace", "Search code in the open repository"},
	}},
	{"inbox", "Notifications", "Run inbox first. Opening a notification leaves its read state unchanged.", []helpExample{
		{"inbox", "List unread notifications"},
		{"unread", "Same as inbox"},
		{"inbox all", "Include read notifications"},
		{"inbox done", "List completed notifications"},
		{"mentions", "Show mentions in the unread list"},
		{"assigned", "Show open items assigned to you"},
		{"open 01", "Read a thread without marking it read"},
		{"read 01", "Preview marking a notification read"},
		{"read 01 --apply", "Mark that notification read"},
		{"done 01", "Preview marking it done"},
		{"mute 01", "Preview muting the thread"},
	}},
	{"issue", "Issues", "At home use list rows. Inside a repo use the GitHub issue number.", []helpExample{
		{"issue", "List issues here or involving you at home"},
		{"issues", "Open the Issues tab of this repository"},
		{"issue closed", "Show closed issues in this repository"},
		{"issue global", "Return to your issues across GitHub"},
		{"issue 01", "At home, read row 01 of the issue list"},
		{"issue #42", "Look up GitHub issue number 42"},
		{"issue new Fix empty results", "Preview an issue in the open repo"},
	}},
	{"pr", "Pull requests", "At home use list rows. Inside a repo, pr 42 means GitHub PR number 42.", []helpExample{
		{"pr", "At home, list open PRs involving you"},
		{"pulls", "Open the Pull requests tab of this repository"},
		{"pr cli/cli all", "List open and closed pull requests for a repository"},
		{"pr global", "Return to your pull requests across GitHub"},
		{"pr 01", "At home, read the first PR in the list"},
		{"pr #3", "Find PR number 3 or show matching rows"},
		{"pr diff 01", "At home, see the first PR's patch"},
		{"pr checks 42", "In a repo, check PR number 42"},
		{"pr new main Add usage examples", "Preview a PR from this branch into main"},
	}},
	{"issue pr", "Issue and PR conversations", "List issues or PRs first. Actions always take a row, even inside a repo.", []helpExample{
		{"read 01", "Read the description, events and comments"},
		{"reply 01 Thanks for checking", "Preview a reply"},
		{"assign 01 @octocat", "Add an assignee"},
		{"label 01 needs review", "Add one label, including spaces"},
		{"unlabel 01 needs review", "Remove that label"},
		{"close 01", "Preview closing the issue or PR"},
		{"reopen 01", "Preview reopening it"},
	}},
	{"pr", "Reviews and CI", "Use PR rows. Replace HEAD_SHA with the full Head value from open 01.", []helpExample{
		{"draft 01", "Convert an open PR to draft"},
		{"ready 01", "Mark a draft ready for review"},
		{"review", "List PRs awaiting your review"},
		{"review 01", "Read reviews and inline comments"},
		{"review request 01 @octocat", "Request a reviewer"},
		{"approve 01 HEAD_SHA", "Approve the reviewed commit"},
		{"changes 01 HEAD_SHA Add tests", "Request changes with a message"},
		{"comment 01 HEAD_SHA main.go 8 Explain", "Comment on new line 8"},
		{"merge 01 HEAD_SHA", "Merge only at that head"},
		{"ci 01", "List checks and their run IDs"},
		{"ci rerun 01 12345", "Use a completed check ID from ci 01"},
	}},
	{"actions", "GitHub Actions", "Run actions inside a repository. Reruns may consume CI minutes.", []helpExample{
		{"actions", "List workflow runs"},
		{"open 01", "List jobs in the selected run"},
		{"actions watch 01", "Poll for completion for up to 150s"},
		{"actions logs 01 ./logs.zip", "Download logs to a new file"},
		{"actions rerun 01", "Preview rerunning a workflow"},
	}},
	{"release", "Releases", "Use the release list for assets, then use the asset list for download.", []helpExample{
		{"release", "List repository releases"},
		{"release latest", "Read the latest release and assets"},
		{"release assets 01", "List assets from release row 01"},
		{"download 01 ./build.zip", "Download asset row 01 to a new file"},
		{"release new v1.2.0 Spring update", "Preview a draft release"},
	}},
	{"cs", "Codespaces", "Run cs first. SSH needs gh and OpenSSH. Storage persists after stopping.", []helpExample{
		{"cs", "List your Codespaces"},
		{"cs list", "Same as cs"},
		{"cs status 01", "Check state, branch and pending work"},
		{"cs ssh 01", "Preview connecting to row 01"},
		{"cs ssh 01 --apply", "Start if needed and connect via SSH"},
		{"cs start 01", "Preview a manual start"},
		{"cs start 01 --apply", "Start manually and use compute time"},
		{"cs stop 01", "Preview a manual stop"},
		{"cs stop 01 --apply", "Stop the selected Codespace"},
		{"cs new", "Preview creation on the open branch"},
		{"cs delete 01 sample", "Preview deletion using the exact name"},
	}},
	{"edit", "Vim and local drafts", "Open a repo first. :wq saves a local draft. Only push --apply publishes.", []helpExample{
		{"drafts", "List local checkpoints across sessions"},
		{"recover ID", "Restore an edit in the original repo, branch and revision"},
		{"vim README.md", "Edit a UTF-8 file"},
		{"touch notes.md", "Create an empty draft, then use vim"},
		{"mkdir docs", "Create a directory with .gitkeep"},
		{"mv old.md new.md", "Draft a file rename"},
		{"rm obsolete.md", "Draft a file deletion"},
		{"upload ./local.txt docs/note.txt", "Import a local file into the draft"},
		{"status", "Inspect drafts and staging"},
		{"diff", "Review pending edits"},
		{"discard notes.md", "Immediately drop this file's draft"},
		{"add README.md", "Stage one changed file"},
		{"add .", "Stage every draft"},
		{"commit -m \"Update guide\"", "Prepare a message after staging"},
		{"push", "Preview publishing to the open branch"},
		{"push docs/guide", "Preview publishing to a new branch"},
		{"push docs/guide --apply", "Sign and publish with GnuPG and DCO"},
	}},
}

// Cobra handles leading flags. The prompt and trailing command flags use
// the same lookup without passing a help request to an action handler.
func helpTopic(args []string) ([]string, bool) {
	if len(args) == 0 {
		return nil, false
	}
	switch strings.ToLower(args[0]) {
	case "help", "?", "--help", "-h":
		return args[1:], true
	}
	last := len(args) - 1
	if args[last] == "--help" || args[last] == "-h" {
		return args[:last], true
	}
	return nil, false
}

func (a *App) showHelp(words []string) error {
	topic := strings.ToLower(strings.Join(words, " "))
	found := false
	for _, group := range manual {
		started := false
		wholeGroup := topic == "" || strings.Contains(" "+group.topic+" ", " "+topic+" ")
		for _, ex := range group.examples {
			if !wholeGroup && !strings.HasPrefix(strings.ToLower(ex.command)+" ", topic+" ") {
				continue
			}
			if !found {
				a.print("\n  %s  %s  ·  Command examples\n", a.Strong(console.Mint, "X_GIT"), version)
				if topic == "" {
					a.print("  x_git [flags] [command]  ·  Try x_git --help cs in your terminal.\n")
					a.print("  The first group runs in your shell. All other groups run inside x_git.\n")
				}
				a.print("  GitHub changes are previews unless you append %s.\n", a.Strong(console.Amber, "--apply"))
				found = true
			}
			if !started {
				a.print("\n  %s\n  %s\n", a.Strong(console.Iris, "◆ "+group.title), a.Paint(console.Steel, group.note))
				if group.topic == "cs" {
					a.print("  Running uses compute. SSH exit stops only an instance started here.\n  After a crash, check cs status 01 and stop it manually if needed.\n")
				}
				started = true
			}
			const column = 37
			gap := strings.Repeat(" ", max(2, column-len(ex.command)))
			if 2+len(ex.command)+len(gap)+len(ex.description) > a.width {
				gap = "\n      "
			}
			a.print("  %s%s%s\n", a.Paint(console.Sky, ex.command), gap, ex.description)
		}
	}
	if !found {
		return fmt.Errorf("no examples for %q · use help to list commands", clean(topic))
	}
	if topic == "" {
		a.print("\n  %s\n", a.Paint(console.Mint, "Look up one topic with x_git --help pr or type help cs inside x_git."))
	}
	a.print("\n")
	return nil
}
