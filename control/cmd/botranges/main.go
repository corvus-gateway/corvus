// botranges builds the snapshot of verified bot networks (control/internal/bots/ranges.json)
// from the lists the vendors publish. It runs when a release is prepared and in CI, never
// in an installation: corvus-control only uses the snapshot compiled into it.
//
//	botranges -update [-force]   download every list and rewrite ranges.json
//	botranges -check             download every list and compare with ranges.json
//
// Exit status: 0 up to date (or written), 1 the published networks differ from the
// snapshot or the snapshot is getting old (-check), 2 a list could not be downloaded or
// read, 3 usage. Only HTTPS is used, redirects included; each list may have at most
// 1 MiB and each bot 4096 networks, none wider than /16 (IPv4) or /32 (IPv6) and none in
// private, reserved or documentation ranges. A bot losing more than half of its
// networks needs -force.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"corvus/control/internal/bots"
)

// refreshAfter: -check asks for a new snapshot once it is this old, well before the
// gateway stops calling claims from outside it fake (bots.MaxAge).
const refreshAfter = 21 * 24 * time.Hour

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, httpFetcher(nil), time.Now()))
}

func run(args []string, stdout, stderr io.Writer, get fetcher, now time.Time) int {
	fs := flag.NewFlagSet("botranges", flag.ContinueOnError)
	fs.SetOutput(stderr)
	update := fs.Bool("update", false, "download the lists and rewrite the snapshot")
	check := fs.Bool("check", false, "download the lists and compare them with the snapshot")
	force := fs.Bool("force", false, "accept a bot losing more than half of its networks")
	catPath := fs.String("catalog", "control/internal/bots/catalog.json", "bot catalogue")
	outPath := fs.String("ranges", "control/internal/bots/ranges.json", "snapshot file")
	if err := fs.Parse(args); err != nil || *update == *check || fs.NArg() > 0 {
		fmt.Fprintln(stderr, "usage: botranges -update [-force] | -check  [-catalog file] [-ranges file]")
		return 3
	}
	raw, err := os.ReadFile(*catPath)
	if err != nil {
		fmt.Fprintln(stderr, "botranges:", err)
		return 2
	}
	cat, err := bots.ParseCatalog(raw)
	if err != nil {
		fmt.Fprintln(stderr, "botranges:", err)
		return 2
	}
	var old *bots.Snapshot
	if b, err := os.ReadFile(*outPath); err == nil {
		// an unreadable old snapshot only loses the shrink check
		if old, err = bots.ParseSnapshot(b, cat); err != nil {
			fmt.Fprintln(stderr, "botranges: the current snapshot is not usable:", err)
			old = nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	// -check compares without the shrink limit: a large removal is drift to report
	s, err := build(ctx, get, cat, old, *force || *check, now)
	if err != nil {
		fmt.Fprintln(stderr, "botranges:", err)
		return 2
	}
	if *check {
		if old == nil {
			fmt.Fprintln(stdout, "no usable snapshot: run botranges -update")
			return 1
		}
		changes := diff(old, s)
		for _, l := range changes {
			fmt.Fprintln(stdout, l)
		}
		age := old.Age(now)
		if age > refreshAfter {
			fmt.Fprintf(stdout, "the snapshot is %d days old (generated %s); verified bots stop flagging fakes at %d days\n",
				int(age.Hours()/24), old.Generated.Format(time.RFC3339), int(bots.MaxAge.Hours()/24))
		}
		if len(changes) > 0 || age > refreshAfter {
			return 1
		}
		fmt.Fprintln(stdout, "bot ranges are up to date")
		return 0
	}
	out, err := encode(s)
	if err != nil {
		fmt.Fprintln(stderr, "botranges:", err)
		return 2
	}
	if err := os.WriteFile(*outPath, out, 0o644); err != nil {
		fmt.Fprintln(stderr, "botranges:", err)
		return 2
	}
	if old != nil {
		for _, l := range diff(old, s) {
			fmt.Fprintln(stdout, l)
		}
	}
	fmt.Fprintf(stdout, "wrote %s (%d bytes)\n", *outPath, len(out))
	return 0
}
