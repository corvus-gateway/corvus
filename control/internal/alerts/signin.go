package alerts

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	"corvus/control/internal/signin"
)

// signinFindings: login pages with many failed sign-ins (whatever the client addresses,
// so guessing spread over many IPs shows up too), and two-step events administrators
// should know about (an authenticator registered, a recovery code used).
func signinFindings(src SigninSource, on func(string) (Rule, bool), win func(Rule) time.Duration,
	mins func(time.Duration) string, tr map[string]string, now time.Time) []finding {
	var out []finding
	if r, ok := on("signin_failed"); ok && r.Threshold > 0 {
		w := min(win(r), time.Hour) // the service keeps one hour
		counts := src.Failures(w, now)
		hosts := make([]string, 0, len(counts))
		for h := range counts {
			hosts = append(hosts, h)
		}
		sort.Strings(hosts)
		for _, h := range hosts {
			n := counts[h]
			if float64(n) >= r.Threshold {
				out = append(out, finding{rule: "signin_failed", key: h, title: fmt.Sprintf(tr["signin_failed"], h), subject: h,
					text:   fmt.Sprintf(tr["signin_failedText"], mins(w), n),
					fields: [][2]string{{tr["host"], h}, {tr["count"], fmt.Sprint(n)}}})
			}
		}
	}
	events := src.DrainEvents() // drained every round, also while the rule is off
	if _, ok := on("signin_2fa"); !ok {
		return out
	}
	for _, e := range events {
		title, text := tr["signin_enrolled"], tr["signin_enrolledText"]
		if e.Kind == signin.EventRecoveryUsed {
			title, text = tr["signin_recovery"], tr["signin_recoveryText"]
		}
		out = append(out, finding{rule: "signin_2fa", key: e.Kind + "|" + e.User + "|" + strconv.FormatInt(e.Time.UnixNano(), 10), oneShot: true,
			title: fmt.Sprintf(title, e.User), subject: e.User,
			text:   fmt.Sprintf(text, e.User, e.Host),
			fields: [][2]string{{tr["user"], e.User}, {tr["host"], e.Host}, {tr["client"], e.Client}}})
	}
	return out
}
