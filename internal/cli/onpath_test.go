package cli

import "testing"

func TestOnPathKnowsAProgramFromAName(t *testing.T) {
	if !OnPath("sh") || OnPath("no-such-program-anywhere") {
		t.Fatal("sh is a program on every computer iroost runs on; the other is not")
	}
}
