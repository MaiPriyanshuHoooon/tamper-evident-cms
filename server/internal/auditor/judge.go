package auditor

// What is expected in the command log of the main database, and what is kept of a command (SDS §6).

import (
	"net/netip"
	"slices"
	"strings"
	"unicode"
)

// LogRules says where the accounts of the main database sign in from.
type LogRules struct {
	// AuditorAddress is the address of the Auditor server, as the main server sees it.
	AuditorAddress string
	// Admins gives each Super Admin's database account the address of its computer.
	Admins map[string]string
}

// local is what the log writes for a sign-in from Server 1 itself.
const local = "[local]"

// What each kind of account does in ordinary work, by the first word of a command.
var (
	readWords   = strings.Fields("select with show set begin start commit end rollback savepoint release deallocate")
	appWords    = append(strings.Fields("insert update delete"), readWords...)
	backupWords = append(strings.Fields("lock copy prepare execute declare fetch close reset"), readWords...)
	adminWords  = append(strings.Fields("explain vacuum analyze reset discard"), readWords...)

	// The only structure cms-server makes: the private tables of one transaction in which the check on opening
	// a case builds the expected rows (SDS §5.1). Written as shape leaves them, in small letters.
	appTables = []string{
		"create temporary table cases (like public.cases including all) on commit drop",
		"create temporary table case_files (like public.case_files including all) on commit drop",
		"create temporary table items (like public.items including all) on commit drop",
	}
)

// judge tells what one record with an account is: an alert, a notice, or neither.
// refused is a command refused for lack of right, or a refused sign-in. cut is a
// command too long to be read whole.
func (r LogRules) judge(l LogLine, command string, cut bool) (alert, notice bool) {
	host := l.Address
	if i := strings.LastIndexByte(host, ':'); i >= 0 {
		host = host[:i] // the port
	}
	refused := l.SQLState == "42501" || strings.HasPrefix(l.SQLState, "28")
	service := func(from bool, words []string, statements ...string) bool {
		return !from || l.Program == "psql" || refused || cut || !only(command, words, statements...)
	}
	switch l.Account {
	case "cms_app":
		return service(host == local, appWords, appTables...), false
	case "cms_backup":
		return service(host == local, backupWords), false
	case "cms_auditor_ro":
		return service(sameAddress(host, r.AuditorAddress), readWords), false
	}
	computer, admin := r.Admins[l.Account]
	if !admin || !sameAddress(host, computer) || refused || cut || !only(command, adminWords) {
		return true, false
	}
	return false, true
}

func sameAddress(a, b string) bool {
	x, errX := netip.ParseAddr(a)
	y, errY := netip.ParseAddr(b)
	return errX == nil && errY == nil && x.Unmap() == y.Unmap()
}

// only tells whether each statement of a command (as shape leaves it) begins with
// one of the words and takes no other role, or is one of the whole statements given.
func only(command string, words []string, statements ...string) bool {
	for statement := range strings.SplitSeq(command, ";") {
		statement = strings.ToLower(strings.TrimSpace(statement))
		if slices.Contains(statements, statement) {
			continue
		}
		w := strings.FieldsFunc(statement, func(r rune) bool {
			return !unicode.IsLetter(r) && r != '_' && r != '?'
		})
		if len(w) == 0 {
			continue
		}
		if !slices.Contains(words, w[0]) {
			return false
		}
		if w[0] != "set" {
			continue
		}
		rest := w[1:]
		for len(rest) > 0 && (rest[0] == "session" || rest[0] == "local") {
			rest = rest[1:]
		}
		// "?" is a quoted name, which could be any of the two.
		if len(rest) > 0 && slices.Contains([]string{"role", "authorization", "session_authorization", "?"}, rest[0]) {
			return false
		}
	}
	return true
}

// shape is a command with every literal, quoted text and comment taken out, so
// that no password and no personal data is kept. What follows PASSWORD is left
// out as far as the end of its statement. A quote that does not close, or one
// whose end is not certain, drops the rest.
func shape(q string) string {
	var b strings.Builder
	hidden := false // after PASSWORD
	put := func(s string) {
		if !hidden {
			b.WriteString(s)
		}
	}
	word := func(c byte) bool {
		return c == '_' || c >= 0x80 || c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z'
	}
	span := func(i int, more func(byte) bool) int {
		for i < len(q) && more(q[i]) {
			i++
		}
		return i
	}
	previous := "" // the word just before, for E'...'
	for i := 0; i < len(q); {
		c, start, last := q[i], i, previous
		previous = ""
		switch {
		case strings.HasPrefix(q[i:], "--"):
			i = span(i, func(c byte) bool { return c != '\n' && c != '\r' })
			put(" ")
		case strings.HasPrefix(q[i:], "/*"):
			depth := 0
			for i < len(q) {
				switch {
				case strings.HasPrefix(q[i:], "/*"):
					depth, i = depth+1, i+2
				case strings.HasPrefix(q[i:], "*/"):
					depth, i = depth-1, i+2
				default:
					i++
				}
				if depth == 0 {
					break
				}
			}
			put(" ")
		case c == '\'' || c == '"':
			escapes := c == '\'' && strings.EqualFold(last, "e")
			closed := false
			for i++; i < len(q) && !closed; i++ {
				switch {
				case escapes && q[i] == '\\':
					i++
				case q[i] == c && i+1 < len(q) && q[i+1] == c:
					i++
				case q[i] == c:
					closed = true
					// With standard_conforming_strings off this quote would not close.
					if c == '\'' && !escapes && q[i-1] == '\\' {
						i = len(q)
					}
				}
			}
			put("?")
		case c == '$' && i+1 < len(q) && (q[i+1] < '0' || q[i+1] > '9'):
			end := span(i+1, word)
			if end == len(q) || q[end] != '$' {
				put("$")
				i++
				break
			}
			tag := q[start : end+1]
			if n := strings.Index(q[end+1:], tag); n < 0 {
				i = len(q)
			} else {
				i = end + 1 + n + len(tag)
			}
			put("?")
		case c >= '0' && c <= '9' && (i == 0 || q[i-1] != '$'):
			i = span(i, func(c byte) bool { return word(c) || c == '.' })
			put("?")
		case word(c):
			i = span(i, func(c byte) bool { return word(c) || c == '$' })
			previous = q[start:i]
			put(previous)
			if strings.EqualFold(previous, "password") {
				hidden = true
			}
		default:
			if c == ';' {
				hidden = false
			}
			put(q[i : i+1])
			i++
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
