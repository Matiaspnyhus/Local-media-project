# a trial repair in my own copy: what the chosen folder's drive says is asked once, and held against that drive only
S="/tmp/claude-0/s/468649698126/scratchpad/chk-lib-drives2"
p=f"{S}/src-trial/internal/library/libraries.go"; s=open(p).read()
def sub(a,b):
    global s
    assert s.count(a)==1,(s.count(a),a); s=s.replace(a,b)
sub("""	if own := ownFolder(q); own != "" {
		if in, _ := lies(ctx, p, own, apartPatience); in {""","""	// (What its own drive says is asked first, and on its own: should that
	// drive fall silent, it must not count as the others' silence.)
	mine, err := patiently(ctx, p, apartPatience, func(context.Context, func()) ([]os.FileInfo, error) {
		if err := touch(p); err != nil {
			return nil, err
		}
		return upwards(p), nil
	})
	if err == ErrSilent {
		return "", Refusal("the drive that folder is on does not answer")
	}
	if own := ownFolder(q); own != "" {
		if in, _ := lies(ctx, p, mine, own, apartPatience); in {""")
sub("lies(ctx, p, f.Path, patience)","lies(ctx, p, mine, f.Path, patience)")
sub("func lies(ctx context.Context, p, q string, patience time.Duration) (in, around bool) {","func lies(ctx context.Context, p string, mine []os.FileInfo, q string, patience time.Duration) (in, around bool) {")
sub("""	w, _ := patiently(ctx, q, patience, func(context.Context, func()) (way, error) {
		return way{leads(p, q), leads(q, p)}, nil
	})
""","""	w, _ := patiently(ctx, q, patience, func(context.Context, func()) (w way, _ error) {
		if len(mine) == 0 || touch(q) != nil {
			return w, nil
		}
		theirs := upwards(q)
		if len(theirs) == 0 {
			return w, nil
		}
		same := func(st os.FileInfo) func(os.FileInfo) bool {
			return func(o os.FileInfo) bool { return os.SameFile(st, o) }
		}
		return way{slices.ContainsFunc(mine, same(theirs[0])), slices.ContainsFunc(theirs, same(mine[0]))}, nil
	})
""")
i=s.index("// leads reports whether"); j=s.index("// below is the same"); s=s[:i]+"""// upwards describes the folder at p and all that it is in, or nothing if it is
// not there. It must be called through patiently. (On Windows os.SameFile asks
// the drive the first time, so that is done here as well.)
func upwards(p string) (out []os.FileInfo) {
	for dir := p; ; dir = filepath.Dir(dir) {
		if st, err := os.Stat(dir); err == nil {
			os.SameFile(st, st)
			out = append(out, st)
		} else if dir == p {
			return nil
		}
		if filepath.Dir(dir) == dir {
			return out
		}
	}
}

"""+s[j:]
if '"slices"' not in s: s=s.replace('	"runtime"\n','	"runtime"\n	"slices"\n',1)
open(p,"w").write(s)
# and setup in one step: the account and the folder in one transaction is for package library to offer; not tried here
