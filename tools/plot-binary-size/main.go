// Command plot-binary-size plots how builder/testdata/binary-size.txt changed
// between two git commits.
//
// For every commit in FROM..TO that touched the file (plus FROM itself as the
// baseline) the file is read with git show. binary-size.html gets one chart
// per optimization level (2, z), with one x position per commit linking to
// that commit on GitHub; each line is one target/package pair. The size
// plotted is the code column only; pass -metric rodata (or data, bss, flash,
// ram) to plot something else.
//
// With -png, one gnuplot PNG per optimization level is also written; that
// needs gnuplot in PATH.
//
// Usage:
//
//	go run ./tools/plot-binary-size [-o outdir] [-absolute] [-metric code]
//		[-png] [-repo-url https://github.com/tinygo-org/tinygo] FROM TO
package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const sizePath = "builder/testdata/binary-size.txt"

const defaultRepo = "https://github.com/tinygo-org/tinygo"

//go:embed template.html
var htmlTemplate string

type sizes struct {
	code, rodata, data, bss int64
}

var metrics = map[string]func(sizes) int64{
	"flash":  func(r sizes) int64 { return r.code + r.rodata + r.data },
	"code":   func(r sizes) int64 { return r.code },
	"rodata": func(r sizes) int64 { return r.rodata },
	"data":   func(r sizes) int64 { return r.data },
	"bss":    func(r sizes) int64 { return r.bss },
	"ram":    func(r sizes) int64 { return r.data + r.bss },
}

type key struct {
	target, pkg, opt string
}

type commit struct {
	sha     string
	ts      int64
	subject string
	rows    map[key]sizes
}

type options struct {
	from, to string
	outdir   string
	metric   string
	repoURL  string
	png      bool
	absolute bool
}

// root is the repository root, so sizePath pathspecs work from any directory.
var root string

func git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

// commits returns the commits oldest first, starting with from.
func commits(from, to string) ([]commit, error) {
	first, err := git("log", "-1", "--format=%H %ct %s", from)
	if err != nil {
		return nil, err
	}
	log, err := git("log", "--reverse", "--format=%H %ct %s", from+".."+to, "--", sizePath)
	if err != nil {
		return nil, err
	}
	var res []commit
	for _, line := range append([]string{strings.TrimSpace(first)}, strings.Split(log, "\n")...) {
		if line == "" {
			continue
		}
		f := strings.SplitN(line, " ", 3)
		if len(f) < 2 {
			return nil, fmt.Errorf("unexpected git log line %q", line)
		}
		ts, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("unexpected git log line %q", line)
		}
		c := commit{sha: f[0], ts: ts}
		if len(f) == 3 {
			c.subject = f[2]
		}
		res = append(res, c)
	}
	return res, nil
}

func parse(text string) map[key]sizes {
	rows := make(map[key]sizes)
	lines := strings.Split(text, "\n")
	for _, line := range lines[min(1, len(lines)):] {
		f := strings.Fields(line)
		if len(f) != 7 {
			continue
		}
		var n [4]int64
		ok := true
		for i := range n {
			v, err := strconv.ParseInt(f[3+i], 10, 64)
			if err != nil {
				ok = false
				break
			}
			n[i] = v
		}
		if !ok {
			continue
		}
		rows[key{f[0], f[1], f[2]}] = sizes{n[0], n[1], n[2], n[3]}
	}
	return rows
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "plot-binary-size:", err)
		os.Exit(1)
	}
}

func run() error {
	var o options
	fs := flag.NewFlagSet("plot-binary-size", flag.ExitOnError)
	fs.StringVar(&o.outdir, "o", ".", "output directory")
	fs.StringVar(&o.outdir, "outdir", ".", "output directory")
	fs.StringVar(&o.metric, "metric", "code", "size column to plot: flash, code, rodata, data, bss or ram")
	fs.StringVar(&o.repoURL, "repo-url", "", "GitHub URL for commit links (default: from origin remote)")
	fs.BoolVar(&o.png, "png", false, "also write gnuplot PNGs (binary-size-OPT.png)")
	fs.BoolVar(&o.absolute, "absolute", false, "plot bytes instead of % change relative to the first commit")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: plot-binary-size [flags] FROM TO")
		fs.PrintDefaults()
	}

	// Allow flags before, between and after the two commits.
	var pos []string
	args := os.Args[1:]
	for {
		fs.Parse(args)
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(pos) != 2 {
		fs.Usage()
		os.Exit(2)
	}
	o.from, o.to = pos[0], pos[1]
	if metrics[o.metric] == nil {
		return fmt.Errorf("unknown metric %q", o.metric)
	}

	top, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	root = strings.TrimSpace(top)

	if err := os.MkdirAll(o.outdir, 0o777); err != nil {
		return err
	}

	all, err := commits(o.from, o.to)
	if err != nil {
		return err
	}
	var history []commit
	for _, c := range all {
		text, err := git("show", c.sha+":"+sizePath)
		if err != nil {
			continue // file did not exist yet
		}
		c.rows = parse(text)
		history = append(history, c)
	}
	if len(history) < 2 {
		return errors.New("fewer than two commits with data in range")
	}

	// Write an index of the commits used, for reference.
	var idx strings.Builder
	for _, c := range history {
		fmt.Fprintf(&idx, "%d\t%s\t%s\n", c.ts, short(c.sha), c.subject)
	}
	if err := os.WriteFile(filepath.Join(o.outdir, "commits.txt"), []byte(idx.String()), 0o666); err != nil {
		return err
	}

	if o.png {
		if err := writePNG(o, history); err != nil {
			return err
		}
	}

	page, err := renderHTML(o, history, repoURL(o.repoURL))
	if err != nil {
		return err
	}
	name := filepath.Join(o.outdir, "binary-size.html")
	if err := os.WriteFile(name, []byte(page), 0o666); err != nil {
		return err
	}
	fmt.Println("wrote", name)
	return nil
}

func short(s string) string {
	return s[:min(10, len(s))]
}

// writePNG writes one gnuplot PNG per opt level; x is the commit time.
func writePNG(o options, history []commit) error {
	metric := metrics[o.metric]
	type point struct {
		ts int64
		v  int64
	}
	series := make(map[key][]point) // keyed by (target, pkg, opt)
	for _, c := range history {
		for k, r := range c.rows {
			series[k] = append(series[k], point{c.ts, metric(r)})
		}
	}

	var opts []string
	for k := range series {
		if !slices.Contains(opts, k.opt) {
			opts = append(opts, k.opt)
		}
	}
	slices.Sort(opts)

	for _, opt := range opts {
		var keys []key
		for k := range series {
			if k.opt == opt {
				keys = append(keys, k)
			}
		}
		slices.SortFunc(keys, func(a, b key) int {
			return strings.Compare(a.target+"\x00"+a.pkg, b.target+"\x00"+b.pkg)
		})

		base := "binary-size-" + opt
		var dat strings.Builder
		var plots []string
		for i, k := range keys {
			pts := series[k]
			ref := pts[0].v
			if ref == 0 {
				ref = 1
			}
			fmt.Fprintf(&dat, "# %s %s\n", k.target, k.pkg)
			for _, p := range pts {
				if o.absolute {
					fmt.Fprintf(&dat, "%d %d\n", p.ts, p.v)
				} else {
					y := float64(p.v-ref) * 100 / float64(ref)
					fmt.Fprintf(&dat, "%d %s\n", p.ts, strconv.FormatFloat(y, 'g', -1, 64))
				}
			}
			dat.WriteString("\n\n")
			plots = append(plots, fmt.Sprintf("'%s.dat' index %d using 1:2 with linespoints title '%s %s'",
				base, i, k.target, k.pkg))
		}
		if err := os.WriteFile(filepath.Join(o.outdir, base+".dat"), []byte(dat.String()), 0o666); err != nil {
			return err
		}

		ylabel := "% change in " + o.metric
		if o.absolute {
			ylabel = o.metric + " bytes"
		}
		script := fmt.Sprintf(`
set terminal pngcairo size 1400,800 font 'sans,10'
set output '%s.png'
set title 'TinyGo binary size, -opt=%s (%s..%s)'
set xdata time
set timefmt '%%s'
set format x '%%Y-%%m-%%d'
set xtics rotate by -45
set ylabel '%s'
set grid
set key outside right top font ',8'
set datafile missing 'NaN'
plot %s
`, base, opt, short(o.from), short(o.to), ylabel, strings.Join(plots, ", \\\n     "))
		if err := os.WriteFile(filepath.Join(o.outdir, base+".gp"), []byte(script), 0o666); err != nil {
			return err
		}
		cmd := exec.Command("gnuplot", base+".gp")
		cmd.Dir = o.outdir
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("gnuplot: %v", err)
		}
		fmt.Println("wrote", filepath.Join(o.outdir, base+".png"))
	}
	return nil
}

var remoteRE = regexp.MustCompile(`^(?:git@|ssh://git@|https?://)([^:/]+)[:/](.+?)(?:\.git)?/?$`)

func repoURL(override string) string {
	if override != "" {
		return strings.TrimRight(override, "/")
	}
	url, err := git("remote", "get-url", "origin")
	if err != nil {
		return defaultRepo
	}
	m := remoteRE.FindStringSubmatch(strings.TrimSpace(url))
	if m == nil {
		return defaultRepo
	}
	return "https://" + m[1] + "/" + m[2]
}

type htmlCommit struct {
	SHA     string `json:"sha"`
	TS      int64  `json:"ts"`
	Subject string `json:"subject"`
}

type htmlData struct {
	URL      string                         `json:"url"`
	Metric   string                         `json:"metric"`
	Absolute bool                           `json:"absolute"`
	Commits  []htmlCommit                   `json:"commits"`
	Opts     map[string]map[string][]*int64 `json:"opts"`
}

// renderHTML draws one chart per opt level. x is the commit index, so every
// commit gets an equally wide, clickable column.
func renderHTML(o options, history []commit, url string) (string, error) {
	metric := metrics[o.metric]
	d := htmlData{
		URL:      url,
		Metric:   o.metric,
		Absolute: o.absolute,
		Opts:     make(map[string]map[string][]*int64),
	}
	for i, c := range history {
		d.Commits = append(d.Commits, htmlCommit{c.sha, c.ts, c.subject})
		for k, r := range c.rows {
			m := d.Opts[k.opt]
			if m == nil {
				m = make(map[string][]*int64)
				d.Opts[k.opt] = m
			}
			name := k.target + " " + k.pkg
			if m[name] == nil {
				m[name] = make([]*int64, len(history))
			}
			v := metric(r)
			m[name][i] = &v
		}
	}
	// json.Marshal escapes <, > and &, so the payload cannot close the
	// script element.
	payload, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	title := html.EscapeString(fmt.Sprintf("TinyGo binary size, %s (%s..%s)", o.metric, o.from, o.to))
	page := strings.ReplaceAll(htmlTemplate, "@@TITLE@@", title)
	return strings.Replace(page, "@@DATA@@", string(payload), 1), nil
}
