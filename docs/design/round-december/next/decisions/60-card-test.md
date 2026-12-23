## 2026-12-23: The graphics card's test is built, but has no button

`internal/hwprobe`, designed in `docs/design/M4-hardware.md` (which replaces what `M4.md` said about graphics cards). It makes its own short films, tries the exact commands on the NVIDIA card, the Intel graphics and the processor, looks at what comes out, measures speeds, and writes a report in which no names or paths should be left. It changes nothing about how films are played. Films go to the card only once a report from the owner's PC has been read.

**No part of it has run on Windows or on a graphics card.** The Windows job at GitHub now runs what can be run there. The rest waits for the owner's PC.

Whoever builds the button has to know:
- closing the program has to end the test *and wait for it*, or the next start says that the PC went down while the card was being tried;
- a film that starts ends the test;
- the words for the owner are in section 4 there.
