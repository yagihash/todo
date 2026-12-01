package ghmint

# The planner role of cage for yagihash/todo: the planner agent, in its sandbox on the user's Mac, reads the repository's
# main and its recent pull requests to choose the next tasks toward the goals. cage writes the tasks; the planner writes
# nothing on GitHub. The ID token is signed by cage with the Secure Enclave key of the machine and verified against the JWKS
# published at the issuer.
issuer := "https://yagihash.github.io/cages"

# No app: ghmint gives its default App. The planner needs no App of its own, because it only reads; what it may do is bounded
# by the permissions below, not by the App.

# Read only, and only what the planner reads: the code and the pull requests. It cannot push, open, review or merge.
permissions := {
	"contents": "read",
	"pull_requests": "read",
}

# sub is the machine (`cage key show` prints it); the other claims say what the token is for.
allow if {
	input.sub == "cage:machine:3ac8816edc56e64f611bbb9c1d16f8333c36c6f52abcf8176d83eeed091453e7"
	input.cage_role == "plan"
	input.repository == "yagihash/todo"
	input.repository_id == "1478006100"
	input.repository_owner_id == "1553908"
}
