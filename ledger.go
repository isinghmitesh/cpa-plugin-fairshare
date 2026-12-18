package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const (
	window5h  = 5 * time.Hour
	window24h = 24 * time.Hour
	window7d  = 7 * 24 * time.Hour
	keepFor   = window7d
)

// event is one finished model call by a team member. Cost is US dollars.
type event struct {
	T     int64   `json:"t"` // unix milliseconds
	User  string  `json:"u"`
	Model string  `json:"m"`
	Cost  float64 `json:"c"`
	In    int64   `json:"in,omitempty"`
	Out   int64   `json:"out,omitempty"`
	CR    int64   `json:"cr,omitempty"`
	CW    int64   `json:"cw,omitempty"`
}

// ledger keeps the last 7 days of events in memory and in a JSON lines file.
// Each event is appended as it arrives; the file is rewritten without old
// events when it is loaded and after every 1000 appends.
type ledger struct {
	path    string
	events  map[string][]event // by user name, oldest first
	appends int
}

func loadLedger(path string, now time.Time) (*ledger, error) {
	l := &ledger{path: path, events: map[string][]event{}}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("fairshare: create data folder: %w", err)
	}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return l, nil
	}
	if err != nil {
		return nil, fmt.Errorf("fairshare: open usage file: %w", err)
	}
	defer f.Close()
	cutoff := now.Add(-keepFor).UnixMilli()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var e event
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.User == "" || e.T < cutoff {
			continue
		}
		l.events[e.User] = append(l.events[e.User], e)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("fairshare: read usage file: %w", err)
	}
	for name := range l.events {
		evs := l.events[name]
		sort.SliceStable(evs, func(i, j int) bool { return evs[i].T < evs[j].T })
	}
	if err := l.rewrite(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *ledger) add(e event, now time.Time) error {
	evs := append(l.events[e.User], e)
	if n := len(evs); n > 1 && evs[n-1].T < evs[n-2].T {
		sort.SliceStable(evs, func(i, j int) bool { return evs[i].T < evs[j].T })
	}
	l.events[e.User] = evs
	l.prune(now)
	l.appends++
	if l.appends >= 1000 {
		l.appends = 0
		return l.rewrite()
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(l.path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("fairshare: append usage: %w", err)
	}
	_, werr := f.Write(append(line, '\n'))
	cerr := f.Close()
	if werr != nil {
		return fmt.Errorf("fairshare: append usage: %w", werr)
	}
	return cerr
}

func (l *ledger) prune(now time.Time) {
	cutoff := now.Add(-keepFor).UnixMilli()
	for name, evs := range l.events {
		i := sort.Search(len(evs), func(i int) bool { return evs[i].T >= cutoff })
		if i == len(evs) {
			delete(l.events, name)
		} else if i > 0 {
			l.events[name] = append([]event(nil), evs[i:]...)
		}
	}
}

// rewrite replaces the file with the events kept in memory.
func (l *ledger) rewrite() error {
	tmp := l.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("fairshare: rewrite usage file: %w", err)
	}
	w := bufio.NewWriter(f)
	names := make([]string, 0, len(l.events))
	for name := range l.events {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for _, e := range l.events[name] {
			line, _ := json.Marshal(e)
			w.Write(line)
			w.WriteByte('\n')
		}
	}
	if err := w.Flush(); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("fairshare: rewrite usage file: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("fairshare: rewrite usage file: %w", err)
	}
	return os.Rename(tmp, l.path)
}

// window returns the events in (now-duration, now]. An event can arrive
// between taking the report timestamp and acquiring the lock.
func (l *ledger) window(name string, duration time.Duration, now time.Time) []event {
	evs := l.events[name]
	from, to := now.Add(-duration).UnixMilli(), now.UnixMilli()
	i := sort.Search(len(evs), func(i int) bool { return evs[i].T > from })
	for len(evs) > i && evs[len(evs)-1].T > to {
		evs = evs[:len(evs)-1]
	}
	return evs[i:]
}

// spend sums a person's cost and request count over the window ending now.
func (l *ledger) spend(name string, window time.Duration, now time.Time) (cost float64, requests int) {
	evs := l.window(name, window, now)
	for _, e := range evs {
		cost += e.Cost
	}
	return cost, len(evs)
}

// hourlyRate counts the last hour only while the person is still spending.
func (l *ledger) hourlyRate(name string, now time.Time) float64 {
	evs := l.window(name, time.Hour, now)
	idle := now.Add(-15 * time.Minute).UnixMilli()
	var rate float64
	for i := len(evs) - 1; i >= 0; i-- {
		if rate == 0 && evs[i].T <= idle {
			return 0
		}
		rate += evs[i].Cost
	}
	return rate
}

// projected5h returns the first millisecond at the limit, or zero.
// Between expirations only projected spend grows. A hit at the exact
// expiry does not count because the old cost has already left the window.
func (l *ledger) projected5h(name string, now time.Time, spend, limit, rate float64) int64 {
	if rate <= 0 || limit <= 0 || spend >= limit {
		return 0
	}
	from := now.Add(-window5h).UnixMilli()
	for _, e := range l.window(name, window5h, now) {
		delay := math.Ceil((limit - spend) * float64(time.Hour.Milliseconds()) / rate)
		if delay < float64(e.T-from) {
			return now.UnixMilli() + int64(delay)
		}
		spend -= e.Cost
	}
	// After the last expiry, only projected spend remains. It stops
	// growing at five hours, even if the person keeps spending.
	if rate*window5h.Hours() >= limit {
		return now.UnixMilli() + int64(math.Ceil(limit*float64(time.Hour.Milliseconds())/rate))
	}
	return 0
}

const bucketWidth = 10 * time.Minute

type bucket struct {
	Cost     float64 `json:"cost"`
	Requests int     `json:"requests"`
}

// seriesEnd is the end of the newest bucket: now rounded up to a whole
// bucket of Unix time, so buckets sit on the clock (:00, :10, ...) and keep
// their contents between refreshes. The newest bucket is still filling.
func seriesEnd(now time.Time) int64 {
	w := bucketWidth.Milliseconds()
	return (now.UnixMilli() + w - 1) / w * w
}

// series counts the same events as spend over 5 hours, (now-5h, now], in
// clock-aligned buckets ending at seriesEnd. One bucket more than 5 hours
// holds so that the whole window fits, so the oldest bucket is partial.
// All users share one end time, so clients can add buckets by index.
func (l *ledger) series(name string, now time.Time) []bucket {
	bins := make([]bucket, window5h/bucketWidth+1)
	evs := l.events[name]
	from, to, end := now.Add(-window5h).UnixMilli(), now.UnixMilli(), seriesEnd(now)
	for i := len(evs) - 1; i >= 0; i-- {
		e := evs[i]
		if e.T <= from {
			break
		}
		if e.T > to {
			continue
		}
		b := &bins[len(bins)-1-int((end-e.T)/bucketWidth.Milliseconds())]
		b.Cost += e.Cost
		b.Requests++
	}
	return bins
}

// costs15m splits the last day at quarter hours so browsers can group
// costs by local hour even at UTC+5:45. Like series, each bucket excludes
// its start and includes its end. The first and last share one quarter.
func (l *ledger) costs15m(name string, now time.Time) []float64 {
	const width = 15 * time.Minute
	costs := make([]float64, window24h/width+1)
	to := now.UnixMilli()
	from := to - window24h.Milliseconds()
	last := (to - 1) / width.Milliseconds()
	evs := l.events[name]
	i := sort.Search(len(evs), func(i int) bool { return evs[i].T > from })
	for _, e := range evs[i:] {
		if e.T > to {
			break
		}
		quarter := (e.T - 1) / width.Milliseconds()
		costs[len(costs)-1-int(last-quarter)] += e.Cost
	}
	return costs
}

// models counts requests per model over the window, for everyone.
func (l *ledger) models(window time.Duration, now time.Time) map[string]int {
	since := now.Add(-window).UnixMilli()
	out := map[string]int{}
	for _, evs := range l.events {
		i := sort.Search(len(evs), func(i int) bool { return evs[i].T > since })
		for _, e := range evs[i:] {
			if e.T <= now.UnixMilli() {
				out[e.Model]++
			}
		}
	}
	return out
}

// freesUpAt is when enough old usage leaves the window for spend to drop
// below limit.
func (l *ledger) freesUpAt(name string, window time.Duration, limit float64, now time.Time) time.Time {
	total, _ := l.spend(name, window, now)
	for _, e := range l.window(name, window, now) {
		total -= e.Cost
		if total < limit {
			return time.UnixMilli(e.T).Add(window)
		}
	}
	return now
}
