## 2026-12-23: The library never loses what was watched

The first of three library pieces. The other two are not begun: films that hide each other because their names are alike (and episodes grouped wrongly), and look-ups at TMDB with a way to put a wrong one right. Database step 7 only adds columns, tables and indexes; the released layout is brought up to date in a test, with every kind of row in every table.

- **A drive that is away is not an empty folder.** A look first reads everything, with patience for a slow drive and an end to it for one that hangs, and then stores it in one short go. What a drive did not say does not count: a folder that cannot be read leaves what is known of it as it was, and so does a library folder that was full and is suddenly empty. Such files are "away" (`files.away`), which is not the same as `missing`; `missing` keeps its meaning, because Relay reads it.
- **A film is known by its content.** A fingerprint is taken in the background (two readers, at most half of the time), and again when size or date change. A moved or renamed film keeps its marks, also into another library folder or on a drive with a new letter. A file with the same content as a film that is known already is one more copy of it, whatever its name; two files that are both new are one film only if their names agree.
- **A folder can be taken out and put back.** What was watched in it is kept aside (`kept_marks`) and given back by content, or by place and size. A folder inside another one, or around it, is refused.
- **One rule for "watched"** (`library/marks.go`): it is kept until the viewer says otherwise. A place counts from one minute or 2 % of the film on. A page that has played nothing changes nothing.
- **A damaged or lost database does not mean starting over.** It is looked over at every start (about a quarter of a second for 50,000 files), given a name that says so, never deleted, and replaced by the newest good copy. There is one copy a day, seven are kept, apart from the updater's own.
- **No file name can stop the program.** A Turkish capital letter did, again and again. A file that makes the program stumble is left out alone, and its name is in the log.
- **How it was tested**: a test lives through random months of moving, renaming, copying, unplugging and watching (`LM_SEEDS` says how many), and compares with what a person would expect. Most of the faults above that nobody had thought of came from it.

New for the page, not offered by any page yet: `PUT /api/items/{id}/watched`, `DELETE /api/items/{id}/place`, the library folders with their state (add, take out, moved), `GET` and `POST /api/libraries/unreadable`, `DELETE /api/notices/{id}`.

What nobody can know, and the program does not pretend to: which of two identical files was moved while neither was seen. Not run on a real Windows PC: finding a drive again by its serial number (GitHub's Windows PC runs a test of the call itself).
