## 2026-12-23: The graphics card's test is built, but has no button

`internal/hwprobe`, designed in `docs/design/M4-hardware.md` (which replaces what `M4.md` said about graphics cards). It makes its own short films, tries the exact commands on the NVIDIA card, the Intel graphics and the processor, looks at what comes out, measures speeds, and writes a report in which no names or paths should be left. It changes nothing about how films are played. Films go to the card only once a report from the owner's PC has been read.

**No part of it has run on a graphics card.** The Windows job at GitHub runs what can be run there without one. The rest waits for the owner's PC.

What the checks changed, beyond single words:
- a card that stood still while its speed was measured is slow, and the report says how slow; it used to be "too slow" without a number;
- when the program or the PC goes down right after a run, the report says that the test did not get far enough, and blames neither the card nor itself;
- what was not done in time because the PC was busy gets a second turn, but after two that did not help there are no more: something hangs then, and the test would take three times as long;
- small mistakes in a picture (2 in 100 brighter, a slight green cast) are noticed with ordinary films and not with HDR ones. The limits are guesses until a report from a real card has been read.

Whoever builds the button has to know:
- closing the program has to end the test *and wait for it*, or the next start says that the PC went down while the card was being tried;
- a film that starts ends the test;
- the words for the owner are in section 4 there.
