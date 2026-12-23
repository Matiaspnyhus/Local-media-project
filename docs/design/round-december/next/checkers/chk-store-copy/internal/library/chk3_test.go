package library

import (
	"fmt"
	"testing"
	"time"
)

// An episode is moved to the number of a newer one that was deleted.
func TestChkOlderEpisodeTakesTheMarkOfADeletedOne(t *testing.T) {
	h := newHouse(t, "Films")
	h.film("Films/Show S01E01.mkv", "e1")
	h.film("Films/Show S01E02.mkv", "e2")
	h.look()
	h.d.Exec(`UPDATE items SET created_at=created_at-7*86400`) // last week's
	h.film("Films/Show S01E03.mkv", "e3")
	h.look()
	h.watch("ann", "Films/Show S01E03.mkv")
	h.remove("Films/Show S01E03.mkv")
	h.move("Films/Show S01E02.mkv", "Films/Show S01E03.mkv")
	h.look()
	t.Log(h.shelf())
	h.marked(map[string]string{"ann Films/Show S01E03.mkv": ""})
}

// The same film with the old item: two films, one deleted, the other put in its place.
func TestChkKnownEpisodeMeetsADeletedOneUnderAnotherPath(t *testing.T) {
	h := newHouse(t, "Films")
	for i := 1; i <= 3; i++ {
		h.film(fmt.Sprintf("Films/Show/Season 1/Show S01E0%d.mkv", i), fmt.Sprint("e", i))
	}
	h.look()
	h.watch("ann", "Films/Show/Season 1/Show S01E01.mkv")
	h.remove("Films/Show/Season 1/Show S01E01.mkv")
	h.look() // the program sees that episode 1 is gone
	h.move("Films/Show/Season 1/Show S01E02.mkv", "Films/Show/Season 1/Show 1x01.mkv")
	h.move("Films/Show/Season 1/Show S01E03.mkv", "Films/Show/Season 1/Show 1x02.mkv")
	h.look()
	t.Log(h.shelf())
	h.marked(map[string]string{"ann Films/Show/Season 1/Show 1x01.mkv": "", "ann Films/Show/Season 1/Show 1x02.mkv": ""})
}

// An hour is added to the date of every file, as when a memory stick with an
// old kind of format is read in summer and in winter.
func TestChkEveryDateIsAnHourOff(t *testing.T) {
	h := newHouse(t, "Films")
	h.film("Films/One (2001).mkv", "one")
	h.film("Films/Two (2002).mkv", "two")
	h.look()
	h.watch("ann", "Films/One (2001).mkv")
	for _, p := range []string{"Films/One (2001).mkv", "Films/Two (2002).mkv"} {
		h.copy(p, p, false)
	}
	res := h.look()
	t.Logf("%+v %s", res, h.shelf())
	h.marked(map[string]string{"ann Films/One (2001).mkv": "watched", "ann Films/Two (2002).mkv": ""})
	_ = time.Now
}
