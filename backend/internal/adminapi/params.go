package adminapi

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/superfive666/catan-island/backend/internal/admin"
	"github.com/superfive666/catan-island/backend/internal/store"
)

// Parameter bounds (§8.1).
const (
	minTZ          = -720
	maxTZ          = 840
	maxSpanDays    = 366
	defaultDays    = 30
	defaultLimit   = 25
	maxLimit       = 100
	maxOffset      = 10000
	maxQueryRunes  = 40
	maxTargetIDLen = 32
)

var (
	idRE       = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
	numberRE   = regexp.MustCompile(`^[1-9][0-9]{5}$`)
	dateRE     = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	targetIDRE = regexp.MustCompile(`^[0-9a-z_]{1,32}$`)
	minDate    = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	auditActions = map[string]bool{admin.ActLoginOK: true, admin.ActLoginFailed: true, admin.ActLoginLocked: true,
		admin.ActLogout: true, admin.ActBan: true, admin.ActUnban: true, admin.ActRevokeSessions: true,
		admin.ActRemoveFromRoom: true, admin.ActResetNickname: true, admin.ActQuarantineRoom: true}
	auditTargets = map[string]bool{store.AuditUser: true, store.AuditRoom: true, store.AuditSession: true,
		store.AuditSystem: true}
)

// pathID parses an {id} path segment; malformed ids are 404 exactly like unknown ones (no existence oracle).
func pathID(s string) (int64, bool) {
	if !idRE.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

// validNumber reports a well-formed room number.
func validNumber(s string) bool { return numberRE.MatchString(s) }

// intParam parses an optional integer query parameter within [lo, hi].
func intParam(q url.Values, key string, def, lo, hi int) (int, error) {
	v := q.Get(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		return 0, badRequest(key + ": must be an integer from " + strconv.Itoa(lo) + " to " + strconv.Itoa(hi))
	}
	return n, nil
}

// tzOffset parses tz_offset: minutes east of UTC, -720..840, default 0.
func tzOffset(q url.Values) (int, error) {
	return intParam(q, "tz_offset", 0, minTZ, maxTZ)
}

// page parses limit (1-100, default 25) and offset (0-10000, default 0).
func page(q url.Values) (int, int, error) {
	limit, err := intParam(q, "limit", defaultLimit, 1, maxLimit)
	if err != nil {
		return 0, 0, err
	}
	offset, err := intParam(q, "offset", 0, 0, maxOffset)
	return limit, offset, err
}

func parseDate(s string) (time.Time, bool) {
	if !dateRE.MatchString(s) {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

// parseRange parses from/to (inclusive local dates, both or neither) and tz_offset. The default is the 30 local
// days ending today; spans over 366 days, dates before 2020-01-01 and dates after tomorrow are rejected.
func parseRange(q url.Values, now time.Time) (admin.Range, error) {
	tz, err := tzOffset(q)
	if err != nil {
		return admin.Range{}, err
	}
	today := admin.LocalDate(now, tz)
	fromS, toS := q.Get("from"), q.Get("to")
	if fromS == "" && toS == "" {
		return admin.NewRange(today.AddDate(0, 0, 1-defaultDays), today, tz), nil
	}
	if fromS == "" || toS == "" {
		return admin.Range{}, badRequest("from and to: give both or neither")
	}
	from, ok1 := parseDate(fromS)
	to, ok2 := parseDate(toS)
	switch {
	case !ok1 || !ok2:
		return admin.Range{}, badRequest("from and to: must be dates YYYY-MM-DD")
	case from.After(to):
		return admin.Range{}, badRequest("from: must not be after to")
	case from.Before(minDate):
		return admin.Range{}, badRequest("from: must be 2020-01-01 or later")
	case to.After(today.AddDate(0, 0, 1)):
		return admin.Range{}, badRequest("to: must be at most tomorrow")
	}
	r := admin.NewRange(from, to, tz)
	if r.Days() > maxSpanDays {
		return admin.Range{}, badRequest("range: at most 366 days")
	}
	return r, nil
}

// enumParam returns the parameter's value if it is one of allowed, def when absent.
func enumParam(q url.Values, key, def string, allowed ...string) (string, error) {
	v := q.Get(key)
	if v == "" {
		return def, nil
	}
	for _, a := range allowed {
		if v == a {
			return v, nil
		}
	}
	return "", badRequest(key + ": must be one of " + strings.Join(allowed, ", "))
}

// userQuery parses the user list parameters; sort keys and order are whitelisted here and again in the store.
func userQuery(q url.Values) (store.UserQuery, error) {
	uq := store.UserQuery{ID: -1}
	text := strings.TrimSpace(q.Get("q"))
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > maxQueryRunes || hasControl(text) {
		return uq, badRequest("q: at most 40 characters, no control characters")
	}
	uq.Q = strings.ToLower(text)
	if n, ok := pathID(strings.TrimPrefix(text, "#")); ok {
		uq.ID = n
	}
	var err error
	if uq.Status, err = enumParam(q, "status", "all", "all", "active", "banned"); err != nil {
		return uq, err
	}
	if uq.Kind, err = enumParam(q, "kind", "all", "all", "google", "dev"); err != nil {
		return uq, err
	}
	if uq.Sort, err = enumParam(q, "sort", "created_at", sortKeys(store.UserSorts)...); err != nil {
		return uq, err
	}
	if uq.Order, err = enumParam(q, "order", "desc", "asc", "desc"); err != nil {
		return uq, err
	}
	uq.Limit, uq.Offset, err = page(q)
	return uq, err
}

func sortKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, unicode.IsControl)
}

// gameQuery parses the game history parameters.
func gameQuery(q url.Values, now time.Time) (store.GameQuery, error) {
	r, err := parseRange(q, now)
	if err != nil {
		return store.GameQuery{}, err
	}
	sp := r.Span()
	gq := store.GameQuery{From: sp.From, To: sp.To}
	if gq.Status, err = enumParam(q, "status", "all", "all", "playing", "finished", "abandoned"); err != nil {
		return gq, err
	}
	if gq.Sort, err = enumParam(q, "sort", "started_at", "started_at", "duration", "actions"); err != nil {
		return gq, err
	}
	if gq.Order, err = enumParam(q, "order", "desc", "asc", "desc"); err != nil {
		return gq, err
	}
	gq.Limit, gq.Offset, err = page(q)
	return gq, err
}

// auditFilter parses the audit log filters.
func auditFilter(q url.Values) (store.AuditFilter, error) {
	f := store.AuditFilter{Action: q.Get("action"), TargetType: q.Get("target_type"), TargetID: q.Get("target_id")}
	switch {
	case f.Action != "" && !auditActions[f.Action]:
		return f, badRequest("action: unknown audit action")
	case f.TargetType != "" && !auditTargets[f.TargetType]:
		return f, badRequest("target_type: must be user, room, session or system")
	case f.TargetID != "" && (len(f.TargetID) > maxTargetIDLen || !targetIDRE.MatchString(f.TargetID)):
		return f, badRequest("target_id: at most 32 characters of [0-9a-z_]")
	}
	return f, nil
}
