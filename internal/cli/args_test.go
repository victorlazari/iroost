package cli

import "testing"

func TestArgIsAWordOrNothing(t *testing.T) {
	args := []string{"a", "b"}
	if Arg(args, 0) != "a" || Arg(args, 1) != "b" || Arg(args, 2) != "" || Arg(nil, 0) != "" {
		t.Fatal("Arg returns the word at i, or nothing past the end")
	}
}

func TestFirstIsTheFirstValueThatIsSet(t *testing.T) {
	if First("", "b", "c") != "b" || First("a", "b") != "a" || First("", "") != "" || First() != "" {
		t.Fatal("First returns the first value that is not empty")
	}
}
