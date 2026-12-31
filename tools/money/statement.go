package money

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Payment is one line of a bank statement. Amounts are in cents.
type Payment struct {
	Date    string `json:"date"` // 2026-11-03
	Payee   string `json:"payee"`
	Key     string `json:"key"` // the same for every payment to this payee
	Cents   int64  `json:"cents"`
	In      bool   `json:"in"`
	Sure    bool   `json:"sure"` // the balance or a sign proves in or out
	Repeats bool   `json:"repeats"`

	raw string
}

// Statement is what the code could read from one or more statements.
type Statement struct {
	Currency string    `json:"currency"` // a code such as EUR, or empty
	Payments []Payment `json:"payments"` // oldest first
	Twice    int       `json:"twice"`    // left out, because two files have them
}

// File is the text of one PDF.
type File struct {
	Name  string   `json:"name"`
	Pages []string `json:"pages"`
}

const months = "jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec"

var (
	isoDate   = regexp.MustCompile(`\b(20\d\d)[-/.](\d{1,2})[-/.](\d{1,2})\b`)
	numDate   = regexp.MustCompile(`\b(\d{1,2})([-/.])(\d{1,2})(?:[-/.](20\d\d|\d\d))?\b`)
	dayMonth  = regexp.MustCompile(`(?i)\b(\d{1,2})[ -]?(` + months + `)[a-z]*\.?(?:[ ,-]+(20\d\d|\d\d)\b)?`)
	monthDay  = regexp.MustCompile(`(?i)\b(` + months + `)[a-z]*\.? (\d{1,2})\b(?:,? (20\d\d))?`)
	yearOnly  = regexp.MustCompile(`\b20[1-4]\d\b`)
	amount    = regexp.MustCompile(`(?i)([-+−–(]?)\s?(?:[€$£৳₹¥]|\b(?:EUR|USD|GBP|BDT|INR|Tk|Rs)\b\.?)?\s?([-+−–]?)(\d{1,3}(?:[.,'’]\d{2,3})+|\d+)([.,])(\d{2})(\)?)(?:\s?(CR|DR|OD)\b|([-+−–])(?:\s|$)|)`)
	opening   = regexp.MustCompile(`(?i)opening balance|start(ing)? balance|previous balance|brought forward|balance b/?f|old balance`)
	noPayment = regexp.MustCompile(`(?i)balance|brought forward|carried forward|\btotals?\b|\bsub-?total|overdraft limit|credit limit|interest rate`)
	comesIn   = regexp.MustCompile(`(?i)salary|payroll|refund|interest (paid|earned)|received|deposit|cash ?back`)
)

// date finds the first date of a line. dmy says that 3/11 is 3 November.
func date(line string, dmy bool, year int) (y, m, d int, rest string, ok bool) {
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	month := func(s string) int { return strings.Index(months, strings.ToLower(s))/4 + 1 }
	try := func(re *regexp.Regexp, take func(g []string)) bool {
		at := re.FindStringSubmatchIndex(line)
		if at == nil || at[0] > 24 { // the date is one of the first things in a line
			return false
		}
		y, m, d = 0, 0, 0
		take(re.FindStringSubmatch(line))
		if y > 0 && y < 100 {
			y += 2000
		}
		if y == 0 {
			y = year
		}
		if m < 1 || m > 12 || d < 1 || d > 31 {
			return false
		}
		rest = line[:at[0]] + " " + line[at[1]:]
		return true
	}
	switch {
	case try(isoDate, func(g []string) { y, m, d = num(g[1]), num(g[2]), num(g[3]) }):
	case try(dayMonth, func(g []string) { d, m, y = num(g[1]), month(g[2]), num(g[3]) }):
	case try(monthDay, func(g []string) { m, d, y = month(g[1]), num(g[2]), num(g[3]) }):
	case try(numDate, func(g []string) {
		if g[2] == "." && g[4] == "" && !regexp.MustCompile(`^\s*\d{1,2}\.\d{2}\.?\s`).MatchString(line) {
			return // 12.50 is an amount
		}
		if d, m, y = num(g[1]), num(g[3]), num(g[4]); !dmy {
			d, m = m, d
		}
	}):
	default:
		return 0, 0, 0, line, false
	}
	return y, m, d, rest, true
}

type token struct {
	cents int64
	sign  int // -1 out, +1 in, 0 not said
}

// amounts takes the amounts out of a line.
func amounts(line string) (list []token, rest string) {
	rest = amount.ReplaceAllStringFunc(line, func(s string) string {
		g := amount.FindStringSubmatch(s)
		whole := strings.Map(func(r rune) rune {
			if unicode.IsDigit(r) {
				return r
			}
			return -1
		}, g[3])
		n, err := strconv.ParseInt(whole+g[5], 10, 64)
		if err != nil {
			return s
		}
		t := token{cents: n}
		switch marks := g[1] + g[2] + g[8]; {
		case strings.ContainsAny(marks, "-−–"), g[1] == "(" && g[6] == ")", strings.EqualFold(g[7], "DR"), strings.EqualFold(g[7], "OD"):
			t.sign = -1
		case strings.Contains(marks, "+"), strings.EqualFold(g[7], "CR"):
			t.sign = 1
		}
		list = append(list, t)
		return " "
	})
	return list, rest
}

type line struct {
	Payment
	sign    int
	balance *int64
}

func signed(t token) int64 {
	if t.sign < 0 {
		return -t.cents
	}
	return t.cents
}

// read gets the payments out of the text of one statement.
func read(pages []string) []Payment {
	text := strings.Join(pages, "\n")
	year := 0
	for _, y := range yearOnly.FindAllString(text, -1) {
		n, _ := strconv.Atoi(y)
		year = max(year, n)
	}
	// 3/11 or 11/3? A number above 12 can only be a day.
	dmy := true
	for _, g := range numDate.FindAllStringSubmatch(text, -1) {
		a, _ := strconv.Atoi(g[1])
		if b, _ := strconv.Atoi(g[3]); g[2] != "." && b > 12 && b <= 31 && a <= 12 {
			dmy = false
		}
	}
	var lines []line
	var first *int64 // the balance before the first line
	day, waiting := "", ""
	newest := 0
	for _, raw := range strings.Split(text, "\n") {
		s := strings.Join(strings.Fields(raw), " ")
		y, m, d, rest, dated := date(s, dmy, year)
		if dated {
			if _, _, _, r, two := date(rest, dmy, year); two && len(strings.Fields(rest)) > 1 {
				rest = r // some banks print a second date
			}
			newest = max(newest, y*100+m)
		}
		found, words := amounts(rest)
		if opening.MatchString(words) || opening.MatchString(rest) {
			if len(found) > 0 && first == nil {
				b := signed(found[len(found)-1])
				first = &b
			}
			continue
		}
		if noPayment.MatchString(words) && (!dated || len(found) < 2) { // New Balance is a shop
			waiting = ""
			continue
		}
		if dated {
			day, waiting = fmt.Sprintf("%04d-%02d-%02d", y, m, d), ""
			if len(found) == 0 {
				waiting = words // the amount is on the next line
				continue
			}
		}
		if len(found) == 0 {
			if n := len(lines); waiting != "" {
				waiting += " " + words
			} else if n > 0 && lines[n-1].Payee == "" {
				lines[n-1].raw += " " + words // “Card payment”, and the shop on the next line
				lines[n-1].Payee = clean(lines[n-1].raw)
			}
			continue
		}
		if day == "" {
			continue
		}
		l := line{Payment: Payment{Date: day, raw: strings.TrimSpace(waiting + " " + words)}}
		undated := !dated && waiting == ""
		waiting = ""
		// One amount; or an amount and the balance; or money out, money in and the balance.
		t := found[0]
		if len(found) > 2 && t.cents == 0 {
			t = found[1]
		}
		if len(found) > 1 {
			b := signed(found[len(found)-1])
			l.balance = &b
		}
		if undated && (l.balance == nil && len(lines) == 0 || !strings.ContainsFunc(words, unicode.IsLetter)) {
			continue
		}
		l.Cents, l.sign, l.Payee = t.cents, t.sign, clean(l.raw)
		if l.Cents > 0 {
			lines = append(lines, l)
		}
	}
	// A statement over New Year without years: December belongs to the year before.
	if newest > 0 && !strings.Contains(text, fmt.Sprint(newest/100-1)) {
		hasJan, hasDec := false, false
		for _, l := range lines {
			hasJan, hasDec = hasJan || l.Date[5:7] == "01", hasDec || l.Date[5:7] == "12"
		}
		if hasJan && hasDec && len(lines) > 0 && lines[0].Date[5:7] == "12" {
			for i := range lines {
				if m := lines[i].Date[5:7]; m > "06" {
					lines[i].Date = fmt.Sprint(newest/100-1) + lines[i].Date[4:]
				}
			}
		}
	}
	// Oldest first or newest first: the order in which the balance fits.
	turned := make([]line, len(lines))
	for i, l := range lines {
		turned[len(lines)-1-i] = l
	}
	a, b := prove(lines, first), prove(turned, first)
	if b > a {
		lines = turned
	}
	guess(lines)
	out := make([]Payment, len(lines))
	for i, l := range lines {
		if out[i] = l.Payment; out[i].Payee == "" {
			out[i].Payee = "Payment"
		}
		out[i].Key = key(out[i].Payee)
	}
	return out
}

// prove uses the balance to decide what came in and what went out. Some banks
// print the balance only once a day, so it looks for the one way to add up the
// payments between two balances. It returns how many payments it is sure of.
func prove(lines []line, first *int64) (sure int) {
	before := first
	from := 0
	for i := range lines {
		if lines[i].balance == nil {
			continue
		}
		if before != nil {
			part := lines[from : i+1]
			want := *lines[i].balance - *before
			if signs, ok := onlyWay(part, want, true); ok {
				sure += settle(part, signs)
			} else if signs, ok := onlyWay(part, want, false); ok {
				sure += settle(part, signs)
			}
		}
		before, from = lines[i].balance, i+1
	}
	return sure
}

func settle(part []line, in []bool) int {
	for i := range part {
		part[i].In, part[i].Sure = in[i], true
	}
	return len(part)
}

const maxBetween = 14 // payments between two balances

func onlyWay(part []line, want int64, trust bool) ([]bool, bool) {
	if len(part) > maxBetween {
		return nil, false
	}
	var found []bool
	ways := 0
	in := make([]bool, len(part))
	var walk func(i int, sum int64)
	walk = func(i int, sum int64) {
		if ways > 1 {
			return
		}
		if i == len(part) {
			if sum == want {
				ways++
				found = append([]bool{}, in...)
			}
			return
		}
		if s := part[i].sign; !trust || s <= 0 {
			in[i] = false
			walk(i+1, sum-part[i].Cents)
		}
		if s := part[i].sign; !trust || s >= 0 {
			in[i] = true
			walk(i+1, sum+part[i].Cents)
		}
	}
	walk(0, 0)
	return found, ways == 1
}

// guess decides about the payments that no balance proves.
func guess(lines []line) {
	minus, plain := 0, 0
	for _, l := range lines {
		switch l.sign {
		case -1:
			minus++
		case 0:
			plain++
		}
	}
	for i := range lines {
		l := &lines[i]
		switch {
		case l.Sure:
		case minus > 0 && minus >= plain: // money out has a minus sign
			l.In, l.Sure = l.sign >= 0, true
		case minus > 0: // a card statement: a minus is money back
			l.In = l.sign != 0
		case l.sign > 0:
			l.In, l.Sure = true, true
		default:
			l.In = comesIn.MatchString(l.raw)
		}
	}
}

var (
	noise = regexp.MustCompile(`(?i)\b(card (payment|purchase|transaction)|pos( purchase| payment)?|direct debit|standing order|debit card|credit card|(visa|mastercard|maestro)( debit)?|contactless|purchase|online (payment|transfer)|bank transfer|(payment|transfer|paid|sent) (to|from)|sepa( transfer| direct debit)?|value date|ref(erence)?( no)?|card ending|ending|eur|usd|gbp|bdt|inr|tk|rs)\b[:.]?`)
	codes = regexp.MustCompile(`\S*\d{4,}\S*|\S*[*#]+\S*\d\S*|\b\d{1,2}:\d{2}\b|\b\d+\b`)
	marks = regexp.MustCompile(`[*#_|/:;,()€$£৳₹¥]+|\s[-–.]+(\s|$)|^[-–.]+`)
)

// clean keeps the name of a payee and drops codes, dates and card words.
func clean(s string) string {
	s = codes.ReplaceAllString(s, " ")
	s = noise.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(marks.ReplaceAllString(" "+s+" ", " ")), " ")
	s = strings.Trim(s, " -–.")
	if s == strings.ToUpper(s) { // CORNER CAFE → Corner Cafe
		w := strings.Fields(strings.ToLower(s))
		for i, x := range w {
			r := []rune(x)
			r[0] = unicode.ToUpper(r[0])
			w[i] = string(r)
		}
		s = strings.Join(w, " ")
	}
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60])
	}
	return s
}

// key joins “Corner Cafe Elmsby” and “CORNER CAFE 12”.
func key(payee string) string {
	w := strings.FieldsFunc(strings.ToLower(payee), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return strings.Join(w[:min(2, len(w))], " ")
}

// Read puts the payments of all files together.
func Read(files []File) (*Statement, error) {
	st := &Statement{Payments: []Payment{}}
	text := ""
	seen := map[string]int{} // how often another file has this payment
	for _, f := range files {
		here := map[string]int{}
		for _, p := range read(f.Pages) {
			id := fmt.Sprint(p.Date, p.Cents, p.In, p.Key)
			if here[id]++; here[id] <= seen[id] {
				st.Twice++
				continue
			}
			st.Payments = append(st.Payments, p)
		}
		for id, n := range here {
			seen[id] = max(seen[id], n)
		}
		text += strings.Join(f.Pages, "\n")
	}
	if len(st.Payments) == 0 {
		return nil, fmt.Errorf("no payments found. Is this a bank statement? Every payment needs a date and an amount such as 12.50")
	}
	st.Currency = currency(text)
	sort.SliceStable(st.Payments, func(a, b int) bool { return st.Payments[a].Date < st.Payments[b].Date })
	repeats(st.Payments)
	return st, nil
}

func currency(text string) string {
	best, most := "", 0
	for _, c := range []struct{ code, re string }{{"EUR", `€|\bEUR\b`}, {"USD", `(^|[^A-Z])\$|\bUSD\b`}, {"GBP", `£|\bGBP\b`}, {"BDT", `৳|\bBDT\b|\bTk\b`}, {"INR", `₹|\bINR\b|\bRs\b`}} {
		if n := len(regexp.MustCompile(c.re).FindAllString(text, -1)); n > most {
			best, most = c.code, n
		}
	}
	return best
}

// repeats marks payments that come back every month. The amount may change a
// little, as with a price rise. When it changes more, as with energy, it takes
// three months in a row.
func repeats(list []Payment) {
	by := map[string][]int{}
	for i, p := range list {
		if !p.In {
			by[p.Key] = append(by[p.Key], i)
		}
	}
	for _, at := range by {
		change := func(n int) int64 { // in percent, or 100 when it isn't a month later
			a, b := list[at[n-1]], list[at[n]]
			if gap := days(b.Date) - days(a.Date); gap < 25 || gap > 35 {
				return 100
			}
			return max(b.Cents-a.Cents, a.Cents-b.Cents) * 100 / a.Cents
		}
		for n := 1; n < len(at); n++ {
			if change(n) <= 6 {
				list[at[n-1]].Repeats, list[at[n]].Repeats = true, true
			}
			if n > 1 && change(n) <= 15 && change(n-1) <= 15 {
				list[at[n-2]].Repeats, list[at[n-1]].Repeats, list[at[n]].Repeats = true, true, true
			}
		}
	}
}

// days counts days well enough to compare two dates.
func days(date string) int {
	var y, m, d int
	_, _ = fmt.Sscanf(date, "%d-%d-%d", &y, &m, &d)
	return (y*12+m)*30 + min(d, 30)
}
