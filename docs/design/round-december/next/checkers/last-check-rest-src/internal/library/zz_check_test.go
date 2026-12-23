package library

import "testing"

func TestZTwoDevices(t *testing.T) {
	const film = 7_200_000
	m := Mark{}.After(Report{600_000, film, NotSaid}, 1) // the PC, paused at 10 min
	m = m.After(Report{5_400_000, film, NotSaid}, 2)     // the phone, at 90 min
	t.Log("on the phone:", m)
	m = m.After(Report{600_000, film, NotSaid}, 3) // Back on the PC
	t.Log("after Back on the PC:", m)
	m = Mark{Place: 5_400_000, Length: film, At: 2}
	t.Log("left before anything came:", m.After(Report{0, film, NotSaid}, 3))
}
