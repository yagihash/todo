package ghmint

# The gate role of cage for yagihash/todo. The ID token is signed by cage with the Secure Enclave key of the machine and
# verified against the JWKS published at the issuer.
issuer := "https://yagihash.github.io/cages"

app := "yagihash-cage-gate"

# Write only check runs: the gate decides, GitHub auto-merge merges.
permissions := {
	"checks": "write",
	"pull_requests": "read",
	"contents": "read",
	"issues": "read",
}

# sub is the machine (`cage key show` prints it); the other claims say what the token is for.
allow if {
	input.sub == "cage:machine:3ac8816edc56e64f611bbb9c1d16f8333c36c6f52abcf8176d83eeed091453e7"
	input.cage_role == "gate"
	input.repository == "yagihash/todo"
	input.repository_id == "1478006100"
	input.repository_owner_id == "1553908"
}
