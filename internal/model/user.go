package model

// User is a GitHub account: an author, reviewer, commenter, or actor. ID is
// the GraphQL node ID, populated only where a query actually selects it —
// today, MentionableUsers (needed to build a RequestReviewersInput's
// userIds when adding a brand-new individual reviewer, M5) and Viewer (for
// consistency with MentionableUsers, though nothing currently needs the
// viewer's own ID); every other User-producing query (an author, a
// commenter, an actor, …) leaves it empty, since none of those contexts
// ever sends a User back to a mutation that needs its ID.
type User struct {
	ID    string
	Login string
	Name  string
}

// Label is a repository label attached to a pull request. ID is the
// GraphQL node ID, needed to build an UpdatePullRequestInput's labelIds
// when editing a pull request's labels (M5); it is empty for a label
// mapped from a context that never selected it (none does, as of M5).
type Label struct {
	ID    string
	Name  string
	Color string
}

// ReviewerKind distinguishes the kind of entity a review was requested from.
type ReviewerKind string

// Known reviewer kinds.
const (
	ReviewerKindUser  ReviewerKind = "User"
	ReviewerKindTeam  ReviewerKind = "Team"
	ReviewerKindBot   ReviewerKind = "Bot"
	ReviewerKindOther ReviewerKind = "Other"
)

// Reviewer is a requested reviewer: an individual user, a team, or a bot
// (Copilot). ID is the GraphQL node ID (a User, Team or Bot ID), needed to
// build a RequestReviewsInput's userIds/teamIds/botIds when editing a pull
// request's reviewers (M5); it is empty for a Mannequin/EnterpriseTeam/
// removed reviewer, none of which RequestReviewers can target directly.
type Reviewer struct {
	ID          string
	Login       string
	Kind        ReviewerKind
	AsCodeOwner bool
}

// CopilotReviewer is the GitHub Copilot code review bot. It is hardcoded
// because no API lists the bots that can be requested as reviewers
// (mentionableUsers returns Users only); gh CLI hardcodes it too. The node
// ID is the global one on github.com.
var CopilotReviewer = Reviewer{
	ID:    "BOT_kgDOCnlnWA",
	Login: "copilot-pull-request-reviewer",
	Kind:  ReviewerKindBot,
}
