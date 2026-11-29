package service

import "testing"

func TestNormalizeStudentVariants(t *testing.T) {
	if got := NormalizeStudent("  علي  كاظم "); got != "علی کاظم" {
		t.Fatalf("got %q", got)
	}
	if NormalizeStudent("Alice   Smith") != NormalizeStudent("alice smith") {
		t.Fatal("latin case/spacing not normalized")
	}
}

func TestShuffleDeterministic(t *testing.T) {
	items := []int{1, 2, 3, 4, 5}
	a, b := Shuffle(items, 42), Shuffle(items, 42)
	for i := range a {
		if a[i] != b[i] {
			t.Fatal("shuffle changed between calls")
		}
	}
}

func TestNormalizeDescription(t *testing.T) {
	got := NormalizeDescription("  one\r\ntwo\n\n\n\nthree  ")
	if got != "one\ntwo\n\nthree" {
		t.Fatalf("got %q", got)
	}
	if NormalizeDescription(" \n\r\n ") != "" {
		t.Fatal("whitespace description should be empty")
	}
}
