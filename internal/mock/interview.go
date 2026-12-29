package mock

import (
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/runbook-cloud/sevzero/internal/scenario"
	"github.com/runbook-cloud/sevzero/internal/session"
)

const (
	// InterviewID is the Sitting.Exam identifier for a mixed Linux + Kubernetes
	// timed interview drill.
	InterviewID = "interview"

	// DefaultInterviewMinutes is the default clock length for an interview drill.
	DefaultInterviewMinutes = 60

	// DefaultInterviewRoleMinutes is the default clock length for a role-focused
	// interview drill (e.g. --role sre, platform, or devops).
	DefaultInterviewRoleMinutes = 45

	InterviewRoleSRE      = "sre"
	InterviewRolePlatform = "platform"
	InterviewRoleDevOps   = "devops"
)

// InterviewRoles returns the supported interview role focus names in stable order.
func InterviewRoles() []string {
	return []string{InterviewRoleSRE, InterviewRolePlatform, InterviewRoleDevOps}
}

// NormalizeInterviewRole canonicalizes a user-supplied interview role name.
// Returns ("", false) when role is unrecognized.
func NormalizeInterviewRole(role string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case InterviewRoleSRE:
		return InterviewRoleSRE, true
	case InterviewRolePlatform:
		return InterviewRolePlatform, true
	case InterviewRoleDevOps:
		return InterviewRoleDevOps, true
	default:
		return "", false
	}
}

// IsInterview reports whether the sitting is a mixed interview drill rather
// than a certification exam sitting.
func (s *Sitting) IsInterview() bool {
	return s != nil && s.Exam == InterviewID
}

// InterviewCandidate is a hands-on scenario eligible for a mixed interview
// drill.
type InterviewCandidate struct {
	ID          string
	Track       string
	Topic       string
	Type        string
	Limit       time.Duration
	HasIncident bool
	HasSymptom  bool
}

// InterviewCandidates filters specs to hands-on Linux and Kubernetes fix/task
// scenarios suitable for timed interview drills.
func InterviewCandidates(specs []*scenario.Spec) []InterviewCandidate {
	var out []InterviewCandidate
	for _, s := range specs {
		if s.Track != scenario.TrackLinux && s.Track != scenario.TrackK8s {
			continue
		}
		if s.Type != scenario.TypeFix && s.Type != scenario.TypeTask {
			continue
		}
		if s.Duration() <= 0 {
			continue
		}
		out = append(out, InterviewCandidate{
			ID:          s.ID,
			Track:       s.Track,
			Topic:       s.Topic,
			Type:        s.Type,
			Limit:       s.Duration(),
			HasIncident: s.Incident != nil,
			HasSymptom:  strings.TrimSpace(s.Symptom) != "",
		})
	}
	return out
}

// DrawInterview draws a balanced timed playlist mixing Linux and Kubernetes
// hands-on scenarios (fix and task) whose time limits fill up to WorkShare of
// length. It balances Linux and Kubernetes tracks, prefers incident/repair
// (fix) scenarios over build tasks, prefers distinct failure domains across
// picks, and honors DrawOptions.Short by preferring <= ShortLimit scenarios.
func DrawInterview(candidates []InterviewCandidate, length time.Duration, rng *rand.Rand, opts DrawOptions) []Item {
	budget := time.Duration(float64(length) * WorkShare)
	if budget <= 0 || len(candidates) == 0 {
		return nil
	}

	pools := map[string][]InterviewCandidate{
		scenario.TrackLinux: orderInterviewPool(candidates, scenario.TrackLinux, rng, opts),
		scenario.TrackK8s:   orderInterviewPool(candidates, scenario.TrackK8s, rng, opts),
	}

	remaining := budget
	picked := map[string]bool{}
	topicCounts := map[string]int{}
	trackCount := map[string]int{}
	trackTime := map[string]time.Duration{}
	var items []Item

	role, _ := NormalizeInterviewRole(opts.Role)
	// Start with Linux when both tracks are available (or Kubernetes first for
	// platform/sre role drills), then balance tracks according to the role.
	for {
		order := preferredTrackOrderForRole(role, trackCount, trackTime)
		drawn := false
		for _, track := range order {
			c, ok := pickInterviewCandidate(pools[track], picked, topicCounts, remaining)
			if !ok {
				continue
			}
			picked[c.ID] = true
			topicCounts[normalizeFailureDomain(c.Topic)]++
			trackCount[track]++
			trackTime[track] += c.Limit
			remaining -= c.Limit
			items = append(items, Item{
				Scenario: c.ID,
				Domain:   c.Track + "/" + c.Topic,
				Limit:    session.Duration(c.Limit),
			})
			drawn = true
			break
		}
		if !drawn {
			return items
		}
	}
}

func orderInterviewPool(candidates []InterviewCandidate, track string, rng *rand.Rand, opts DrawOptions) []InterviewCandidate {
	role, _ := NormalizeInterviewRole(opts.Role)
	var tiers [8][]InterviewCandidate
	for _, c := range candidates {
		if c.Track != track || c.Limit <= 0 {
			continue
		}
		if opts.Blind && !c.HasSymptom {
			continue
		}
		tier := interviewTierForRole(c, opts.Short, role)
		tiers[tier] = append(tiers[tier], c)
	}
	var out []InterviewCandidate
	for i := range tiers {
		t := tiers[i]
		sort.Slice(t, func(a, b int) bool { return t[a].ID < t[b].ID })
		rng.Shuffle(len(t), func(a, b int) { t[a], t[b] = t[b], t[a] })
		out = append(out, t...)
	}
	return out
}

func interviewTierForRole(c InterviewCandidate, preferShort bool, role string) int {
	base := interviewTier(c, preferShort)
	if role == "" {
		return base
	}
	if matchesInterviewRole(c, role) {
		return base
	}
	return base + 4
}

func matchesInterviewRole(c InterviewCandidate, role string) bool {
	topic := strings.ToLower(strings.TrimSpace(c.Topic))
	switch role {
	case InterviewRoleSRE:
		if c.HasIncident || strings.Contains(strings.ToLower(c.ID), "cascading-") {
			return true
		}
		if c.Type != scenario.TypeFix {
			return false
		}
		switch topic {
		case "control-plane", "networking", "network", "dns", "disk", "process", "limits", "load", "probes":
			return true
		}
		return false
	case InterviewRolePlatform:
		switch topic {
		case "control-plane", "networking", "gateway", "rbac", "security", "upgrades", "storage", "resources", "cluster", "etcd":
			return true
		}
		return false
	case InterviewRoleDevOps:
		switch topic {
		case "workloads", "config", "probes", "dns", "files", "systemd", "process", "disk", "network", "scheduling":
			return true
		}
		return false
	default:
		return false
	}
}

func preferredTrackOrderForRole(role string, trackCount map[string]int, trackTime map[string]time.Duration) []string {
	linuxCount, k8sCount := trackCount[scenario.TrackLinux], trackCount[scenario.TrackK8s]
	switch role {
	case InterviewRoleSRE:
		// Target ~1 Linux + 2 Kubernetes for a 45m on-call SRE drill:
		// pick 1 Linux early, then favor Kubernetes up to a 2:1 ratio.
		if linuxCount == 0 {
			return []string{scenario.TrackLinux, scenario.TrackK8s}
		}
		if k8sCount < linuxCount*2 {
			return []string{scenario.TrackK8s, scenario.TrackLinux}
		}
		return []string{scenario.TrackLinux, scenario.TrackK8s}
	case InterviewRolePlatform:
		// Platform drills lean Kubernetes-heavy while keeping Linux depth when time allows.
		if k8sCount < (linuxCount+1)*2 {
			return []string{scenario.TrackK8s, scenario.TrackLinux}
		}
		return []string{scenario.TrackLinux, scenario.TrackK8s}
	default:
		return preferredTrackOrder(trackCount, trackTime)
	}
}

func interviewTier(c InterviewCandidate, preferShort bool) int {
	isFix := c.Type == scenario.TypeFix
	if preferShort {
		isShort := c.Limit <= ShortLimit
		switch {
		case isShort && isFix:
			return 0
		case isShort:
			return 1
		case isFix:
			return 2
		default:
			return 3
		}
	}
	if isFix {
		return 0
	}
	return 1
}

func preferredTrackOrder(trackCount map[string]int, trackTime map[string]time.Duration) []string {
	linuxCount, k8sCount := trackCount[scenario.TrackLinux], trackCount[scenario.TrackK8s]
	if linuxCount < k8sCount {
		return []string{scenario.TrackLinux, scenario.TrackK8s}
	}
	if k8sCount < linuxCount {
		return []string{scenario.TrackK8s, scenario.TrackLinux}
	}
	if trackTime[scenario.TrackK8s] < trackTime[scenario.TrackLinux] {
		return []string{scenario.TrackK8s, scenario.TrackLinux}
	}
	return []string{scenario.TrackLinux, scenario.TrackK8s}
}

func pickInterviewCandidate(pool []InterviewCandidate, picked map[string]bool, topicCounts map[string]int, remaining time.Duration) (InterviewCandidate, bool) {
	var best InterviewCandidate
	bestCount := -1
	for _, c := range pool {
		if picked[c.ID] || c.Limit <= 0 || c.Limit > remaining {
			continue
		}
		count := topicCounts[normalizeFailureDomain(c.Topic)]
		if count == 0 {
			return c, true
		}
		if bestCount == -1 || count < bestCount {
			best = c
			bestCount = count
		}
	}
	if bestCount >= 0 {
		return best, true
	}
	return InterviewCandidate{}, false
}

// normalizeFailureDomain folds equivalent topic names across Linux and
// Kubernetes tracks so a drill spreads picks across distinct failure domains.
func normalizeFailureDomain(topic string) string {
	t := strings.ToLower(strings.TrimSpace(topic))
	switch t {
	case "network", "networking":
		return "networking"
	case "disk", "storage", "io":
		return "storage"
	case "limits", "load", "resources":
		return "resources"
	default:
		return t
	}
}
