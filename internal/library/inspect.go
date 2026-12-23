package library

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Matiaspnyhus/Local-media-project/internal/probe"
)

// Two things are found out about every file beside everything else, as each
// takes a while: what is in it (picture, sound, length; ffprobe tells), and
// its fingerprint. Both are stored, so each file is read once.
//
// A file that ffprobe can make nothing of is remembered as such, but not
// for ever: the reason may have been another than the file. It is tried
// again after an hour, then after longer and longer times, and at once when
// the program has been updated, as a newer ffprobe comes with it. And it is
// only held against the file if the file can be opened at all and ffprobe
// works. A drive that was unplugged for ten seconds while a new library was
// being inspected used to leave a hundred good films marked as unreadable.

// ProbeResult summarises one round of inspecting files.
type ProbeResult struct {
	Inspected int
	Failed    int // could be opened, and ffprobe could make nothing of them
	PutOff    int // could not be opened; they are tried again soon
	// Broken is why ffprobe itself does not run, if it does not. The round
	// ended there.
	Broken error
}

// notInspected says of a file (f, joined to its library folder l) that
// what is in it as it is now has never been found out, and can be now. (Its
// first part is written as in the index files_pending, or that is no use.)
const notInspected = `((f.probed=0 OR f.probed_size<>f.size OR f.probed_mtime<>f.mtime) AND f.missing=0 AND f.away=0 AND l.away_since=0 AND f.retry_at<=unixepoch())`

// unreadable says that nothing could be made of it as it is now.
const unreadable = `(f.probed=2 AND f.missing=0 AND f.probed_size=f.size AND f.probed_mtime=f.mtime)`

// Pending counts the files that are still to be inspected, and those that
// were and could not be read.
func Pending(q queryer) (pending, failed int, err error) {
	err = q.QueryRow(`SELECT (SELECT count(*) FROM files f JOIN libraries l ON l.id=f.library_id WHERE `+notInspected+`),
		(SELECT count(*) FROM files f WHERE `+unreadable+`)`).Scan(&pending, &failed)
	return
}

// BadFile is a file that nothing could be made of.
type BadFile struct {
	Folder string `json:"folder"` // the library folder
	Path   string `json:"path"`   // the file, from there
	Again  int64  `json:"again"`  // when it is tried again (Unix seconds)
}

// BadFiles lists them, at most as many as limit.
func BadFiles(q queryer, limit int) ([]BadFile, error) {
	rows, err := q.Query(`SELECT l.name, f.rel_path, f.retry_at FROM files f JOIN libraries l ON l.id=f.library_id
		WHERE `+unreadable+` ORDER BY l.name COLLATE NOCASE, f.rel_path LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BadFile{}
	for rows.Next() {
		var u BadFile
		if err := rows.Scan(&u.Folder, &u.Path, &u.Again); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// TryAgain makes the files that could not be read, and those that could not
// be opened a moment ago, due now. It returns how many there are.
func TryAgain(d *sql.DB) (int64, error) {
	res, err := d.Exec(`UPDATE files SET retry_at=0 WHERE missing=0 AND away=0 AND (probed=2 OR retry_at>0)`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ProbePending runs ffprobe on every file that has not been inspected, or
// has changed since it was. See Inspect.
func ProbePending(ctx context.Context, d *sql.DB, ffprobe string) (ProbeResult, error) {
	return Inspect(ctx, d, ffprobe, "")
}

// job is a file about which something is to be found out.
type job struct {
	id, lib, root, rel string
	at                 stamp
	tries              int
	print              bool // its fingerprint is missing or out of date
}

func (j job) path() string { return filepath.Join(j.root, filepath.FromSlash(j.rel)) }

// passed reports whether the file has gone from its path by now, or another
// one is there. (On some drives the date that comes with a folder is
// rounded, and that of the file by itself is not. Such a file must not be
// left out for ever, so a difference of two seconds is none.)
func (j job) passed() bool {
	st, err := os.Stat(j.path())
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	at := stampOf(st)
	return at.size != j.at.size || at.mtime > j.at.mtime+2 || at.mtime < j.at.mtime-2
}

func jobs(d *sql.DB, where string, args ...any) ([]job, error) {
	rows, err := d.Query(`SELECT f.id, f.library_id, l.path, f.rel_path, f.size, f.mtime, f.tries, f.print_size<>f.size OR f.print_mtime<>f.mtime
		FROM files f JOIN libraries l ON l.id=f.library_id WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.id, &j.lib, &j.root, &j.rel, &j.at.size, &j.at.mtime, &j.tries, &j.print); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// inspectPatience is how long a drive may take over one file. (ffprobe is
// given a minute; if it has not even let itself be ended after that, it is
// the drive that hangs.)
var inspectPatience = 90 * time.Second

// Inspect finds out what is in every file for which that is not known, and
// tries those again that could not be read and are due. version is which
// version of the program this is.
//
// The list of files is made at the beginning, and a large library takes
// hours. In the meantime episodes may be given other numbers, and then what
// is read under a path is not what is in the file that had it. What was
// read of one episode used to be stored for another, for good, and the
// second half of it could not be reached. So each file is held against what
// is known of it before it is read and after. If it is not the one that was
// meant, nothing is stored: the next look finds out what is where, and what
// has not been inspected is inspected after that.
func Inspect(ctx context.Context, d *sql.DB, ffprobe, version string) (ProbeResult, error) {
	var res ProbeResult
	if ffprobe == "" {
		return res, nil
	}
	list, err := jobs(d, notInspected+` OR f.probed=2 AND f.missing=0 AND f.away=0 AND l.away_since=0 AND (f.retry_at<=unixepoch() OR f.tried_by<>?)`, version)
	if err != nil {
		return res, err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	type done struct {
		job
		r     probe.Result
		err   error
		print printed
		away  bool // the file could not be opened
		other bool // it is not the file that was meant
	}
	var mu sync.Mutex
	lost := map[string]bool{} // library folders that turned out to be away
	var broken error
	results := make(chan done)
	go func() {
		defer close(results)
		each(4, list, func(j job) {
			mu.Lock()
			skip := lost[j.lib]
			mu.Unlock()
			if skip || ctx.Err() != nil {
				return
			}
			res, err := patiently(ctx, j.root, inspectPatience, func(ctx context.Context, beat func()) (res done, _ error) {
				res = done{job: j, err: errCrashed}
				safely(func() struct{} {
					if res.err = touch(j.path()); res.err == nil && !j.passed() {
						res.r, res.err = probe.Run(ctx, ffprobe, j.path())
					}
					return struct{}{}
				})
				beat()
				if res.other = j.passed(); res.other {
					// (Unless it is not there because the drive has gone.)
					_, err := readFolder(j.root)
					res.away = err != nil
					return res, err
				}
				if res.err == nil && !j.print {
					return res, nil
				}
				res.print = printOne(j.path())
				if res.err == nil || res.err == errCrashed {
					return res, nil
				}
				if res.away = res.print.err != nil; res.away {
					beat()
					_, err := readFolder(j.root)
					return res, err
				}
				return res, probe.Works(ctx, ffprobe)
			})
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				mu.Lock()
				defer mu.Unlock()
				if res.job.id != "" && !res.away {
					broken = err
					stop()
				} else {
					lost[j.lib] = true // its state is found out by the next look
				}
				return
			}
			results <- res
		})
	}()
	var failure error
	for r := range results {
		if failure != nil || r.other {
			continue
		}
		switch {
		case r.away:
			res.PutOff++
			// Another program may have it open, to copy it here for one.
			_, failure = d.Exec(`UPDATE files SET retry_at=? WHERE id=?`, time.Now().Add(time.Minute).Unix(), r.id)
		case r.err != nil:
			res.Failed++
			failure = storeFailure(d, r.job, version)
		default:
			res.Inspected++
			failure = storeProbe(d, r.id, r.at, r.r)
		}
		if failure == nil && r.job.print && r.print.at == r.at {
			failure = storePrints(d, []job{r.job}, map[string]printed{r.rel: r.print})
		}
		if failure != nil {
			stop()
		}
	}
	res.Broken = broken
	if failure != nil {
		return res, failure
	}
	if broken != nil {
		return res, nil
	}
	return res, ctx.Err()
}

// tryAgain is after how long a file is tried again that could not be read
// so many times.
func tryAgain(tries int) time.Duration {
	waits := []time.Duration{time.Hour, 6 * time.Hour, 24 * time.Hour, 3 * 24 * time.Hour, 7 * 24 * time.Hour}
	if tries <= len(waits) {
		return waits[max(tries, 1)-1]
	}
	return 30 * 24 * time.Hour
}

func storeFailure(d *sql.DB, j job, version string) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM streams WHERE file_id=?`, j.id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE files SET probed=2, probed_size=?, probed_mtime=?, tries=?, retry_at=?, tried_by=? WHERE id=?`,
		j.at.size, j.at.mtime, j.tries+1, time.Now().Add(tryAgain(j.tries+1)).Unix(), version, j.id); err != nil {
		return err
	}
	return tx.Commit()
}

func storeProbe(d *sql.DB, fileID string, at stamp, r probe.Result) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM streams WHERE file_id=?`, fileID); err != nil {
		return err
	}
	res, err := tx.Exec(`UPDATE files SET probed=1, probed_size=?, probed_mtime=?, duration_ms=?, container=?, bit_rate=?, tries=0, retry_at=0, tried_by='' WHERE id=?`,
		at.size, at.mtime, r.DurationMs, r.Container, r.BitRate, fileID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil // its folder has been taken out of the library meanwhile
	}
	for _, s := range r.Streams {
		if _, err := tx.Exec(`INSERT INTO streams(file_id,idx,kind,codec,profile,level,width,height,pix_fmt,bit_depth,color_transfer,color_primaries,frame_rate,channels,channel_layout,sample_rate,bit_rate,language,title,is_default,is_forced,is_commentary,is_hearing_impaired,side_data,codec_tag)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			fileID, s.Index, s.Kind, s.Codec, s.Profile, s.Level, s.Width, s.Height, s.PixFmt, s.BitDepth, s.ColorTransfer, s.ColorPrimaries,
			s.FrameRate, s.Channels, s.ChannelLayout, s.SampleRate, s.BitRate, s.Language, s.Title, b(s.Default), b(s.Forced), b(s.Commentary), b(s.HearingImpaired), s.SideData, s.CodecTag); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const printBatch = 100 // files at a time

var printRest = time.Second // (a variable, so that tests need not wait)

// PrintPending takes the fingerprints that are missing or out of date, a
// few files at a time. After an update of the program that can be all of
// them, and somebody may be watching a film from the same disk. So it takes
// its time: it rests for as long as it works, and for a second at least.
// (Each time something is stored, all pages that are open have to read the
// database again.) It ends early when enough says so; what is left is done
// by the next call.
func PrintPending(ctx context.Context, d *sql.DB, enough func() bool) error {
	list, err := jobs(d, `f.missing=0 AND f.away=0 AND l.away_since=0 AND (f.print_size<>f.size OR f.print_mtime<>f.mtime) ORDER BY f.library_id, f.rel_path`)
	if err != nil {
		return err
	}
	for began := time.Now(); len(list) > 0 && ctx.Err() == nil; began = time.Now() {
		n := 1
		for n < min(printBatch, len(list)) && list[n].lib == list[0].lib {
			n++
		}
		var rels []string
		for _, j := range list[:n] {
			rels = append(rels, j.rel)
		}
		root := list[0].root
		prints, err := patiently(ctx, root, drivePatience, func(ctx context.Context, beat func()) (map[string]printed, error) {
			prints := printAll(ctx, beat, 2, root, rels)
			_, err := readFolder(root)
			return prints, err
		})
		if err == nil {
			err = storePrints(d, list[:n], prints)
			if err != nil {
				return err
			}
			if list = list[n:]; len(list) > 0 {
				if enough() {
					return nil
				}
				if n < printBatch {
					continue // the last few of one library folder: on to the next
				}
				select {
				case <-time.After(min(max(time.Since(began), printRest), 2*time.Second)):
				case <-ctx.Done():
				}
			}
			continue
		}
		// The drive has gone; the next look will note it.
		for lib := list[0].lib; len(list) > 0 && list[0].lib == lib; {
			list = list[1:]
		}
	}
	return ctx.Err()
}

func storePrints(d *sql.DB, list []job, prints map[string]printed) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	f := newForest(tx)
	for _, j := range list {
		p, ok := prints[j.rel]
		if !ok || p.err != nil || !p.settled || p.at != j.at {
			continue // it is changing at the moment: the next look sees to it
		}
		var item, before string
		if err := tx.QueryRow(`SELECT v.item_id, f.fingerprint FROM files f JOIN versions v ON v.id=f.version_id WHERE f.id=? AND f.size=? AND f.mtime=?`, j.id, j.at.size, j.at.mtime).
			Scan(&item, &before); err == sql.ErrNoRows {
			continue
		} else if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE files SET fingerprint=?, print_size=size, print_mtime=mtime WHERE id=?`, p.print, j.id); err != nil {
			return err
		}
		if p.print != "" && p.print != before {
			if err := f.knownFrom(item, j.id, p.print, j.at.size); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// knownFrom gives an item what was watched of a film with the same content
// that has gone. A look recognises a moved film by itself, if it can read
// it. When another program had the file open at that moment, it could not.
func (f *forest) knownFrom(item, fileID, print string, size int64) error {
	gone, err := idPairs(f.tx, `SELECT DISTINCT v.item_id, '' FROM files f JOIN versions v ON v.id=f.version_id
		WHERE f.fingerprint=? AND f.size=? AND f.id<>? AND f.missing=1 AND v.item_id<>?
		AND NOT EXISTS (SELECT 1 FROM versions w JOIN files g ON g.version_id=w.id WHERE w.item_id=v.item_id AND g.missing=0)`, print, size, fileID, item)
	if err != nil {
		return err
	}
	for _, g := range gone {
		if err := f.carry(g[0], item); err != nil {
			return err
		}
	}
	list, err := keptMarks(f.tx, ` WHERE fingerprint=? AND size=?`, print, size)
	if err != nil {
		return err
	}
	for _, k := range list {
		if err := f.addMark(k.user, item, k.mark); err != nil {
			return err
		}
	}
	return nil
}
