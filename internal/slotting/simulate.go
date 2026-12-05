package slotting

import (
	"fmt"
	"strconv"
	"strings"
)

// SimColumns is the header of simulation.csv.
var SimColumns = []string{"set", "orders", "lines", "before_m", "after_m",
	"before_mean_order_m", "after_mean_order_m",
	"before_mean_line_m", "after_mean_line_m",
	"reduction_pct", "shorter", "equal", "longer"}

// SimRow is one row of simulation.csv. Text fields are already rounded.
type SimRow struct {
	Set                               string
	Orders, Lines                     int
	BeforeM, AfterM                   string
	BeforeMeanOrderM, AfterMeanOrderM string
	BeforeMeanLineM, AfterMeanLineM   string
	ReductionPct                      string
	Shorter, Equal, Longer            int
	BeforeCM, AfterCM                 int
}

// Values returns the row in SimColumns order.
func (r SimRow) Values() []string {
	i := strconv.Itoa
	return []string{r.Set, i(r.Orders), i(r.Lines), r.BeforeM, r.AfterM,
		r.BeforeMeanOrderM, r.AfterMeanOrderM, r.BeforeMeanLineM, r.AfterMeanLineM,
		r.ReductionPct, i(r.Shorter), i(r.Equal), i(r.Longer)}
}

// roundHalfUp returns num / den rounded half away from zero, for den > 0.
func roundHalfUp(num, den int) int {
	if num < 0 {
		return -roundHalfUp(-num, den)
	}
	return (2*num + den) / (2 * den)
}

// Meters returns cm / 100 / n with 2 decimals, ROUND_HALF_UP. n = 0 gives "0.00".
func Meters(cm, n int) string {
	if n == 0 {
		return "0.00"
	}
	q := roundHalfUp(cm, n) // hundredths of a meter
	sign := ""
	if q < 0 || cm < 0 {
		sign, q = "-", -q
	}
	return fmt.Sprintf("%s%d.%02d", sign, q/100, q%100)
}

// Reduction returns 100 * (before - after) / before with 1 decimal, ROUND_HALF_UP.
// A negative change keeps its sign also when it rounds to zero ("-0.0").
func Reduction(before, after int) string {
	if before == 0 {
		return "0.0"
	}
	t := roundHalfUp(1000*(before-after), before) // tenths of a percent
	sign := ""
	if before-after < 0 {
		sign, t = "-", -t
	}
	return fmt.Sprintf("%s%d.%d", sign, t/10, t%10)
}

// SimulateSet compares the route distance of each order before and after the plan.
func SimulateSet(name string, orders [][]string, before, after map[string]string, layout map[string]Location, p Params) SimRow {
	r := SimRow{Set: name, Orders: len(orders)}
	for _, o := range orders {
		b, a := OrderDistance(o, before, layout, p), OrderDistance(o, after, layout, p)
		r.Lines += len(o)
		r.BeforeCM += b
		r.AfterCM += a
		switch {
		case a < b:
			r.Shorter++
		case a == b:
			r.Equal++
		default:
			r.Longer++
		}
	}
	r.BeforeM, r.AfterM = Meters(r.BeforeCM, 1), Meters(r.AfterCM, 1)
	r.BeforeMeanOrderM, r.AfterMeanOrderM = Meters(r.BeforeCM, r.Orders), Meters(r.AfterCM, r.Orders)
	r.BeforeMeanLineM, r.AfterMeanLineM = Meters(r.BeforeCM, r.Lines), Meters(r.AfterCM, r.Lines)
	r.ReductionPct = Reduction(r.BeforeCM, r.AfterCM)
	return r
}

// Table prints orders, mean meters per order before and after, and the reduction.
func Table(rows []SimRow) string {
	out := []string{fmt.Sprintf("  %-8s%7s%16s%15s%13s", "set", "orders", "before m/order", "after m/order", "reduction %")}
	for _, r := range rows {
		out = append(out, fmt.Sprintf("  %-8s%7d%16s%15s%13s", r.Set, r.Orders, r.BeforeMeanOrderM, r.AfterMeanOrderM, r.ReductionPct))
	}
	return strings.Join(out, "\n")
}
