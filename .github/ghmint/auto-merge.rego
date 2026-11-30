package ghmint

# Turns on auto-merge for pull requests: .github/workflows/auto-merge.yml runs `gh pr merge --auto`. Turning auto-merge on
# guards nothing: the required cage/gate check decides whether GitHub merges. The default App, not one of cage's.
issuer := "https://token.actions.githubusercontent.com"

permissions := {"contents": "write", "pull_requests": "write"}

# Only that workflow, as defined on main, in its own environment, which only main may use. The owner and repository IDs are
# pinned (immutable subject claims), so a recycled name cannot satisfy the rule.
allow if {
	input.sub == "repo:yagihash@1553908/todo@1478006100:environment:auto-merge"
	input.event_name == "pull_request_target"
	input.job_workflow_ref == "yagihash/todo/.github/workflows/auto-merge.yml@refs/heads/main"
}
