package cli_test

import (
	"testing"
	"time"

	"github.com/boivie/koll/internal/domain"
)

// groupsPlan is a three-commit change: each commit a group whose steps pass
// from the agent that writes it to the human who opens the pull request and
// the watcher that waits for its review.
const groupsPlan = `board: work
title: Fix the login form
slug: fix-login-form
driver: victor
sections:
  - slug: commits
    title: Commits
    steps:
      - slug: validate
        title: Validate the form on the server
        description: |
          Check the email and password in the handler before the session is
          made; model it on the signup handler. Gate: go test ./auth green.
        steps:
          - { slug: implement, title: Implement it, owner: claude, description: "Done when: the gate is green and the change is one commit." }
          - { slug: open-the-pr, title: Polish and open the PR, owner: victor, fields: [{ key: pr_url }] }
          - slug: pr-merged
            title: PR merged
            kind: wait
            owner: github
            within: 2d
            rework: [{ title: Address the review, owner: claude }]
            description: "Done when: merged. Changes requested: push back with the review's link."
      - slug: errors
        title: Show the errors next to the fields
        after: [validate]
        description: The handler's errors name a field; show each under it.
        steps:
          - { slug: implement, title: Implement it, owner: claude }
          - { slug: open-the-pr, title: Polish and open the PR, owner: victor, fields: [{ key: pr_url }] }
          - { slug: pr-merged, title: PR merged, kind: wait, owner: github, within: 2d, rework: [{ title: Address the review, owner: claude }] }
      - slug: tests
        title: Browser tests for the form
        after: [errors]
        steps:
          - { slug: implement, title: Implement it, owner: claude }
          - { slug: open-the-pr, title: Polish and open the PR, owner: victor, fields: [{ key: pr_url }] }
          - { slug: pr-merged, title: PR merged, kind: wait, owner: github, within: 2d }
`

// Groups of steps: a plan of three commits, what each command shows of a
// group under way, done and not reached, a no inside a group, a step
// command given a group, and editing a group's spec.
func TestGroups(t *testing.T) {
	h := newHarness(t)
	h.member("claude", domain.KindAgent, "work")
	h.member("github", domain.KindAgent, "work")
	h.okIn("victor", groupsPlan, "task", "create", "-f", "-")
	h.note("The first commit is under way; the other two are not reached.")
	h.ok("claude", "show", "fix-login-form")
	h.ok("claude", "next")
	h.says("in validate (Validate the form on the server)")
	h.ok("claude", "show", "fix-login-form/validate-implement")
	h.ok("claude", "complete", "fix-login-form/validate-implement")
	h.ok("victor", "complete", "fix-login-form/validate-open-the-pr", "--field", "pr_url=https://github.com/acme/app/pull/212")

	h.note("The review asks for changes: the rework joins the group, in front of its gate.")
	h.later(4*time.Hour, "the review comes")
	h.ok("github", "pushback", "work/fix-login-form/validate-pr-merged",
		"--note", "Changes requested by anna: https://github.com/acme/app/pull/212#pullrequestreview-881", "--key", "881")
	h.ok("claude", "next")
	h.says("in validate (Validate the form on the server); round 2")
	h.note("A step in a group shows the group, what its other steps filled, and the group's spec before its own.")
	h.ok("claude", "show", "fix-login-form/validate-address-the-review")
	h.ok("claude", "show", "fix-login-form")
	h.ok("claude", "complete", "fix-login-form/validate-address-the-review")
	h.ok("github", "complete", "fix-login-form/validate-pr-merged")

	h.note("The first commit is done, after two rounds, and folds to one line; the second is under way.")
	h.ok("claude", "claim", "fix-login-form/errors-implement")
	h.ok("claude", "show", "fix-login-form")
	h.ok("victor", "show", "fix-login-form/validate")

	h.note("A group is not a step: a step command names where its turn is.")
	h.koll("claude", "claim", "fix-login-form/errors")
	h.koll("claude", "complete", "work/fix-login-form/errors")

	h.note("Its spec is changed with group edit, as a step's description is.")
	h.koll("claude", "group", "edit", "fix-login-form/errors", "--title", "Errors by the fields")
	h.koll("claude", "group", "edit", "fix-login-form/errors", "--description", "Show each error under its field.", "--reason", "r")
	h.ok("claude", "group", "edit", "fix-login-form/errors", "--version", "1",
		"--description", "Show each error under its field, in red.", "--reason", "victor wants them to stand out")
	h.koll("claude", "group", "edit", "fix-login-form/errors-implement", "--title", "X", "--reason", "r")
	h.ok("claude", "show", "fix-login-form/errors")
	h.ok("victor", "log", "fix-login-form")
	h.golden("groups")
}
