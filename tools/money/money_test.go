package money

import (
	"fmt"
	"strings"
	"testing"
)

func show(list []Payment) string {
	var b strings.Builder
	for _, p := range list {
		sign, sure := "-", ""
		if p.In {
			sign = "+"
		}
		if !p.Sure {
			sure = " ?"
		}
		fmt.Fprintf(&b, "%s %s%d.%02d %s%s\n", p.Date, sign, p.Cents/100, p.Cents%100, p.Payee, sure)
	}
	return b.String()
}

func TestRead(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"out, in and balance", `Statement 2026  Account 12345678
Date Description Out In Balance
01/11/2026 Opening balance 1,000.00
02/11/2026 CARD PAYMENT CORNER CAFE 4471 3.80 996.20
03/11/2026 Salary Moss Ltd 2,500.00 3,496.20
05/11/2026 05/11/2026 Direct debit Elmsby Water 28.90 3,467.30
30/11/2026 Closing balance 3,467.30`, `2026-11-02 -3.80 Corner Cafe
2026-11-03 +2500.00 Salary Moss Ltd
2026-11-05 -28.90 Elmsby Water
`},
		{"newest first", `Balance on 30 Nov 2026
30 Nov 2026 Rent Hill Housing 900.00 1,596.20
12 Nov 2026 Salary Moss 1,500.00 2,496.20
02 Nov 2026 Corner Cafe 3.80 996.20
Opening balance 1,000.00`, `2026-11-02 -3.80 Corner Cafe
2026-11-12 +1500.00 Salary Moss
2026-11-30 -900.00 Rent Hill Housing
`},
		{"balance once a day", `2026
Balance brought forward 500.00
3 Nov Green Basket 20.00
City Metro 5.50
Refund Nordlight 50.00 524.50
4 Nov Lumen Cinema 12.00 512.50`, `2026-11-03 -20.00 Green Basket
2026-11-03 -5.50 City Metro
2026-11-03 +50.00 Refund Nordlight
2026-11-04 -12.00 Lumen Cinema
`},
		{"signs and commas", `Kontoauszug 2026
03.11.2026 Green Basket -1.020,50
04.11.2026 Moss GmbH 2.500,00
05.11.2026 City Metro -5,50`, `2026-11-03 -1020.50 Green Basket
2026-11-04 +2500.00 Moss GmbH
2026-11-05 -5.50 City Metro
`},
		{"American dates, no balance", `Statement period 10/28/2026
10/29/2026 Green Basket $20.00
11/03/2026 Payroll Moss $900.00
11/04/2026 New Balance Store $80.00 $12.00`, `2026-10-29 -20.00 Green Basket ?
2026-11-03 +900.00 Payroll Moss ?
2026-11-04 -80.00 New Balance Store ?
`},
		{"amount on the next line", `2026
Opening balance 100.00
2026-11-02 Transfer to
Priya Nair birthday
25.00 75.00
2026-11-03 Card payment 5.00 70.00
Corner Cafe`, `2026-11-02 -25.00 Priya Nair birthday
2026-11-03 -5.00 Corner Cafe
`},
		{"over New Year", `Statement January 2027
Opening balance 100.00
30 Dec Corner Cafe 5.00 95.00
2 Jan Corner Cafe 5.00 90.00`, `2026-12-30 -5.00 Corner Cafe
2027-01-02 -5.00 Corner Cafe
`},
		{"DR and CR, Indian numbers", `2026 BDT
Opening balance 1,20,000.00 CR
02-Nov-2026 bKash Rana Ahmed 5,000.00 DR 1,15,000.00 CR
03-Nov-2026 Salary 85,000.00 CR 2,00,000.00 CR`, `2026-11-02 -5000.00 bKash Rana Ahmed
2026-11-03 +85000.00 Salary
`},
	} {
		st, err := Read([]File{{"a.pdf", []string{c.text}}})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := show(st.Payments); got != c.want {
			t.Errorf("%s:\n%swant:\n%s", c.name, got, c.want)
		}
	}
	if _, err := Read([]File{{"a.pdf", []string{"Dear Ms Nair, please pay 12.50 soon."}}}); err == nil {
		t.Error("a letter is not a statement")
	}
}

func TestSeveralFiles(t *testing.T) {
	a := File{"oct.pdf", []string{"Opening balance €100.00\n2026-10-05 Streamly 9.99 90.01\n2026-10-07 Corner Cafe 3.00 87.01\n2026-10-07 Corner Cafe 3.00 84.01"}}
	b := File{"nov.pdf", []string{"Opening balance €90.01\n2026-10-07 Corner Cafe 3.00 87.01\n2026-10-07 Corner Cafe 3.00 84.01\n2026-11-05 Streamly 10.49 73.52"}}
	st, err := Read([]File{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Payments) != 4 || st.Twice != 2 || st.Currency != "EUR" {
		t.Errorf("%d payments, %d twice, %q", len(st.Payments), st.Twice, st.Currency)
	}
	for _, p := range st.Payments {
		if p.Repeats != (p.Payee == "Streamly") {
			t.Errorf("%s repeats: %v", p.Payee, p.Repeats)
		}
	}
}

func TestRepeats(t *testing.T) {
	st, err := Read([]File{{"a.pdf", []string{`2026-09-03 City Electricity -61.20
2026-10-03 City Electricity -64.80
2026-11-03 City Electricity -72.15
2026-09-18 Pizza Napoli -23.50
2026-10-16 Pizza Napoli -27.80
2026-11-15 Pizza Napoli -31.20
2026-10-01 Corner Cafe -3.80
2026-10-08 Corner Cafe -3.80`}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range st.Payments {
		if p.Repeats != (p.Payee == "City Electricity") {
			t.Errorf("%s %s repeats: %v", p.Date, p.Payee, p.Repeats)
		}
	}
}
