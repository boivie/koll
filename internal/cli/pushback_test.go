package cli_test

import (
	"testing"
	"time"

	"github.com/boivie/koll/internal/domain"
)

// A pull request with prepared rework, end to end: the watcher pushes back
// with a key, sees the same review again, the rework is done, the gate
// waits again, comes back no a second time and is then approved; the
// rounds that are over fold.
func TestPushbackPullRequest(t *testing.T) {
	h := newHarness(t)
	h.member("claude", domain.KindAgent, "work")
	h.member("github", domain.KindAgent, "work")
	h.listen()

	h.okIn("victor", `board: work
title: Fix the login bug
slug: fix-login
driver: victor
sections:
  - slug: steps
    title: Steps
    steps:
      - slug: write-the-code
        title: Write the code
        owner: claude
      - slug: send-pr-for-review
        title: Send PR for review
        owner: victor
        after: [write-the-code]
      - slug: pr-approved
        title: PR approved
        kind: wait
        owner: github
        after: [send-pr-for-review]
        within: 2d
        rework:
          - slug: address-the-review
            title: Address the review
            owner: claude
            description: |
              The pushback's note links the review. Push the fixes and
              re-request review.
        description: |
          Done when: the PR is approved.
          Changes requested: push back with the review's link, keyed by its id.
      - slug: merge-pr
        title: Merge PR
        owner: victor
        after: [pr-approved]
`, "task", "create", "-f", "-")
	h.says("on no: Address the review (claude)")
	h.ok("claude", "complete", "work/fix-login/write-the-code")
	h.refused("github", "pushback", "work/fix-login/pr-approved", "--note", "too early")
	h.ok("victor", "complete", "work/fix-login/send-pr-for-review")

	h.note("A day on, anna requests changes; the github agent watching the PR reports it.")
	h.later(24*time.Hour, "anna reviews")
	lines := h.ok("github", "pushback", "work/fix-login/pr-approved", "--key", "pullrequestreview-881",
		"--note", "Changes requested by anna: https://github.com/acme/app/pull/212#pullrequestreview-881")
	h.says("turn 1 ended in no", "round 2", "work/fix-login/address-the-review")
	h.expect(lines, "step.pushed_back work/fix-login/pr-approved for claude,victor", "step.ready work/fix-login/address-the-review for claude")

	h.note("The watcher looks at the PR again before anna has reviewed again: the same review, the same key.")
	h.ok("github", "pushback", "work/fix-login/pr-approved", "--key", "pullrequestreview-881",
		"--note", "Changes requested by anna: https://github.com/acme/app/pull/212#pullrequestreview-881")
	h.says("nothing changed")

	h.ok("claude", "next")
	h.says("round 2 after pr-approved came back no")
	h.ok("claude", "show", "work/fix-login/address-the-review")
	h.ok("victor", "show", "work/fix-login")
	h.ok("claude", "claim", "work/fix-login/address-the-review")
	h.ok("claude", "next")
	h.refused("claude", "pushback", "work/fix-login/address-the-review", "--note", "CI is red")
	lines = h.ok("claude", "complete", "work/fix-login/address-the-review")
	h.expect(lines, "step.waiting work/fix-login/pr-approved for github")
	h.ok("github", "show", "work/fix-login/pr-approved")

	h.note("anna requests changes again: round 3.")
	h.later(24*time.Hour, "anna reviews again")
	h.ok("github", "pushback", "work/fix-login/pr-approved", "--key", "pullrequestreview-902",
		"--note", "Still failing on Safari: https://github.com/acme/app/pull/212#pullrequestreview-902")
	h.says("work/fix-login/address-the-review-2")
	h.ok("claude", "complete", "work/fix-login/address-the-review-2")
	h.later(3*time.Hour, "anna approves")
	h.ok("github", "complete", "work/fix-login/pr-approved")

	h.note("Approved: the rounds that are over fold, and --rounds shows them.")
	h.ok("victor", "show", "work/fix-login")
	h.says("rounds 2-3 of work/fix-login/pr-approved are over: 2 steps and 1 turn folded")
	h.ok("victor", "show", "work/fix-login", "--rounds")
	h.ok("victor", "show", "work/fix-login/pr-approved")
	h.ok("victor", "show", "work/fix-login", "--json")
	h.golden("pushback-pr")
}

// Paint with no prepared rework: a held gate the driver says what follows
// for, again with steps in front of it, and instead with another route.
func TestPushbackPaint(t *testing.T) {
	h := newHarness(t)
	h.listen()
	h.ok("victor", "task", "create", "--board", "house", "--title", "Fix the fence")
	h.ok("victor", "step", "add", "fix-the-fence", "Order paint", "--owner", "victor")
	h.ok("victor", "step", "add", "fix-the-fence", "Paint delivered", "--kind", "wait", "--within", "3d", "--owner", "victor", "--after", "order-paint")
	h.ok("victor", "step", "add", "fix-the-fence", "Paint the fence", "--owner", "victor", "--after", "paint-delivered")
	h.ok("victor", "complete", "fix-the-fence/order-paint")

	h.note("Again: the paint shop is out of Falu red, and another store will deliver.")
	h.later(24*time.Hour, "The paint shop writes")
	lines := h.ok("pm", "pushback", "fix-the-fence/paint-delivered", "--note", "The paint shop is out of Falu red")
	h.says("held", "the driver victor has a pushed_back item")
	h.expect(lines, "step.pushed_back house/fix-the-fence/paint-delivered for victor", "attention.added house/fix-the-fence/paint-delivered for victor")
	h.ok("victor", "needs")
	h.ok("victor", "show", "fix-the-fence")
	h.ok("victor", "show", "fix-the-fence/paint-delivered")
	h.refused("victor", "pushback", "fix-the-fence/paint-delivered", "--note", "still out")
	h.ok("victor", "step", "add", "fix-the-fence", "Find a store with Falu red", "--before", "paint-delivered")
	h.ok("victor", "step", "add", "fix-the-fence", "Order the paint there", "--after", "find-a-store-with-falu-red", "--before", "paint-delivered")
	h.ok("victor", "show", "fix-the-fence")
	h.ok("victor", "show", "fix-the-fence/order-the-paint-there")
	h.golden("pushback-paint")
}

// Paint, instead: the hardware store has Falu red on the shelf, so the delivery will
// never happen and the plan goes on by fetching it.
func TestPushbackInstead(t *testing.T) {
	h := newHarness(t)
	h.listen()
	h.ok("victor", "task", "create", "--board", "house", "--title", "Fix the fence")
	h.ok("victor", "step", "add", "fix-the-fence", "Order paint from the paint shop", "--slug", "order-paint", "--owner", "victor")
	h.ok("victor", "step", "add", "fix-the-fence", "Paint delivered", "--kind", "wait", "--within", "3d", "--owner", "victor", "--after", "order-paint")
	h.ok("victor", "step", "add", "fix-the-fence", "Paint the fence", "--owner", "victor", "--after", "paint-delivered")
	h.ok("victor", "complete", "fix-the-fence/order-paint")
	h.ok("victor", "pushback", "fix-the-fence/paint-delivered", "--note", "The paint shop is out of Falu red", "--hold")
	h.ok("victor", "step", "add", "fix-the-fence", "Fetch the paint at the hardware store", "--owner", "victor", "--after", "paint-delivered")
	h.refused("pm", "drop", "fix-the-fence/paint-delivered", "--reason", "out of stock")
	lines := h.ok("pm", "drop", "fix-the-fence/paint-delivered", "--instead", "fetch-the-paint-at-the-hardware-store", "--reason", "The hardware store has it on the shelf")
	h.expect(lines, "instead house/fix-the-fence/fetch-the-paint-at-the-hardware-store")
	h.ok("victor", "show", "fix-the-fence")
	h.says("turn 1: no from victor: The paint shop is out of Falu red", "replaced by house/fix-the-fence/fetch-the-paint-at-the-hardware-store")
	h.ok("victor", "show", "fix-the-fence/paint-delivered")
	h.golden("pushback-instead")
}

// A human reviewing an agent's draft pushes back the review, a work step.
func TestPushbackWorkGate(t *testing.T) {
	h := newHarness(t)
	h.member("claude", domain.KindAgent, "house")
	h.listen()
	h.ok("victor", "task", "create", "--board", "house", "--title", "Write the newsletter")
	h.ok("victor", "step", "add", "write-the-newsletter", "Write the draft", "--owner", "claude")
	h.okIn("victor", "- title: Revise the draft\n  owner: claude\n", "step", "add", "write-the-newsletter", "Review the draft",
		"--owner", "victor", "--after", "write-the-draft", "--rework", "-")
	h.ok("victor", "step", "add", "write-the-newsletter", "Send it", "--owner", "victor", "--after", "review-the-draft")
	h.ok("claude", "complete", "write-the-newsletter/write-the-draft")
	h.ok("victor", "claim", "write-the-newsletter/review-the-draft")
	h.refused("claude", "pushback", "write-the-newsletter/review-the-draft", "--note", "x")
	lines := h.ok("victor", "pushback", "write-the-newsletter/review-the-draft", "--note", "The tone is wrong: warmer, and shorter.")
	h.expect(lines, "step.ready house/write-the-newsletter/revise-the-draft for claude")
	h.ok("claude", "next", "--json")
	h.golden("pushback-work")
}
