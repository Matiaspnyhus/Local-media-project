package library

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

// Two films have each other's names, which is put right by a rename while
// both wait to be inspected; one is a picture of another kind.
func TestChkNextUpAfterTwoDrives(t *testing.T) {
	h := newHouse(t, "Old", "New")
	for i := 1; i <= 3; i++ {
		h.film(fmt.Sprintf("Old/Show/Show S01E0%d.mkv", i), fmt.Sprint("a", i))
		h.film(fmt.Sprintf("New/Show/Show S01E0%d.mkv", i), fmt.Sprint("b", i))
	}
	h.film("Old/rest (1999).mkv", "rest")
	h.look()
	h.watch("ann", "Old/Show/Show S01E01.mkv")
	// The old copies are moved beside the new ones.
	for i := 1; i <= 3; i++ {
		h.move(fmt.Sprintf("Old/Show/Show S01E0%d.mkv", i), fmt.Sprintf("New/Show/Show S01E0%d old.mkv", i))
	}
	h.look()
	h.look()
	t.Log(h.shelf())
	// How it is when the very same is done with files the library did not know.
	g := newHouse(t, "New")
	for i := 1; i <= 3; i++ {
		g.film(fmt.Sprintf("New/Show/Show S01E0%d.mkv", i), fmt.Sprint("b", i))
	}
	g.look()
	for i := 1; i <= 3; i++ {
		g.film(fmt.Sprintf("New/Show/Show S01E0%d old.mkv", i), fmt.Sprint("a", i))
	}
	g.look()
	t.Log(g.shelf())
	_ = context.Background
	_ = os.Stat
	_ = strings.Contains
	_ = probe.Find
}
