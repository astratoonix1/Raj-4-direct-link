package main

import (
	"sort"
	"strconv"
	"strings"
)

// parsePlans: "15d=59,1=99,2=178,3=249" ya khaali.
// Khaali ho to default: 15 din, 1, 2, 3 mahine — lamba plan lene par thoda discount (base rate ₹19 par: 15 din ₹10, 1 mahina ₹19, 2 mahine ₹35, 3 mahine ₹49).
func parsePlans(env string, base int) []Plan {
	if base <= 0 {
		base = 19
	}
	label := func(k int) string {
		switch {
		case k < 0:
			return strconv.Itoa(-k) + " Days"
		case k == 1:
			return "1 Month"
		}
		return strconv.Itoa(k) + " Months"
	}
	mk := func(k, price int) Plan { return Plan{Months: k, Days: planDays(k), Price: price, Label: label(k)} }
	var out []Plan
	for _, part := range strings.Split(env, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		k, ok := parseDur(kv[0])
		p, e2 := strconv.Atoi(strings.TrimSpace(kv[1]))
		if ok && e2 == nil && p > 0 {
			out = append(out, mk(k, p))
		}
	}
	if len(out) == 0 {
		out = []Plan{
			mk(-15, (base*1000/19+50)/100), // base 19 par = 10
			mk(1, base),
			mk(2, (base*2*92+50)/100), // ~8% kam  (19 par = 35)
			mk(3, (base*3*86+50)/100), // ~14% kam (19 par = 49)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Days < out[j].Days })
	return out
}
