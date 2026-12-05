// Package slotting assigns items to pick locations and simulates the walk before and after.
package slotting

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// Zones lists the storage zones in check and plan order.
var Zones = []string{"AMB", "COLD"}

// InputError is bad input or a failed validation. The CLI exits with code 2.
type InputError struct{ Msg string }

func (e *InputError) Error() string { return e.Msg }

func inputErr(format string, a ...any) error { return &InputError{fmt.Sprintf(format, a...)} }

// IsInputError reports whether err is an InputError.
func IsInputError(err error) bool {
	var ie *InputError
	return errors.As(err, &ie)
}

// Params holds the travel model sizes in cm.
type Params struct {
	Pitch, Bay, Front int
}

// DefaultParams gives aisle pitch 400, bay width 120, front offset 300.
func DefaultParams() Params { return Params{Pitch: 400, Bay: 120, Front: 300} }

// Location is one pick location of the layout.
type Location struct {
	ID         string
	Aisle, Bay int
	Zone       string
}

// Item is the zone and the locked flag of one item.
type Item struct {
	Zone   string
	Locked bool
}

// SlotRow is one row of current_slots.csv.
type SlotRow struct{ Item, Location string }

// OrderLine is one row of orders.csv.
type OrderLine struct{ OrderID, Date, Item string }

// Data is the loaded input. The order slices keep the file order.
type Data struct {
	Layout      map[string]Location
	LayoutOrder []string
	Items       map[string]Item
	ItemOrder   []string
	SlotRows    []SlotRow
	OrderLines  []OrderLine
}

type record struct {
	line   int
	fields map[string]string
}

// readCSV reads a CSV file with a header row and returns the named columns, stripped.
func readCSV(path string, cols []string) ([]record, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, inputErr("%s: %v", path, err)
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) // UTF-8 byte order mark
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	header, err := r.Read()
	if err != nil && err != io.EOF {
		return nil, inputErr("%s: %v", path, err)
	}
	index := map[string]int{}
	for k, name := range header {
		index[name] = k
	}
	var missing []string
	for _, c := range cols {
		if _, ok := index[c]; !ok {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return nil, inputErr("%s: missing column(s): %s", path, strings.Join(missing, ", "))
	}
	var out []record
	for line := 2; ; line++ {
		row, err := r.Read()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, inputErr("%s: %v", path, err)
		}
		rec := record{line, map[string]string{}}
		for _, c := range cols {
			if k := index[c]; k < len(row) {
				rec.fields[c] = strings.TrimSpace(row[k])
			} else {
				rec.fields[c] = ""
			}
		}
		out = append(out, rec)
	}
}

func positive(path string, line int, value string) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, inputErr("%s line %d: '%s' is not an integer", path, line, value)
	}
	if n < 1 {
		return 0, inputErr("%s line %d: '%s' must be 1 or more", path, line, value)
	}
	return n, nil
}

func zone(path string, line int, value string) (string, error) {
	for _, z := range Zones {
		if value == z {
			return value, nil
		}
	}
	return "", inputErr("%s line %d: zone '%s' is not AMB or COLD", path, line, value)
}

// Load reads the four input files and validates their format.
func Load(layoutPath, itemsPath, slotsPath, ordersPath string) (*Data, error) {
	d := &Data{Layout: map[string]Location{}, Items: map[string]Item{}}

	rows, err := readCSV(layoutPath, []string{"location_id", "aisle", "bay", "zone"})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		id := r.fields["location_id"]
		if _, dup := d.Layout[id]; dup {
			return nil, inputErr("%s line %d: duplicate location %s", layoutPath, r.line, id)
		}
		aisle, err := positive(layoutPath, r.line, r.fields["aisle"])
		if err != nil {
			return nil, err
		}
		bay, err := positive(layoutPath, r.line, r.fields["bay"])
		if err != nil {
			return nil, err
		}
		z, err := zone(layoutPath, r.line, r.fields["zone"])
		if err != nil {
			return nil, err
		}
		d.Layout[id] = Location{ID: id, Aisle: aisle, Bay: bay, Zone: z}
		d.LayoutOrder = append(d.LayoutOrder, id)
	}

	rows, err = readCSV(itemsPath, []string{"item", "zone", "locked"})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		id := r.fields["item"]
		if _, dup := d.Items[id]; dup {
			return nil, inputErr("%s line %d: duplicate item %s", itemsPath, r.line, id)
		}
		locked := r.fields["locked"]
		if locked != "0" && locked != "1" {
			return nil, inputErr("%s line %d: locked must be 0 or 1", itemsPath, r.line)
		}
		z, err := zone(itemsPath, r.line, r.fields["zone"])
		if err != nil {
			return nil, err
		}
		d.Items[id] = Item{Zone: z, Locked: locked == "1"}
		d.ItemOrder = append(d.ItemOrder, id)
	}

	rows, err = readCSV(slotsPath, []string{"item", "location_id"})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, r := range rows {
		id := r.fields["item"]
		if _, ok := d.Items[id]; !ok {
			return nil, inputErr("%s line %d: item %s is not in items.csv", slotsPath, r.line, id)
		}
		if seen[id] {
			return nil, inputErr("%s line %d: item %s has more than one row", slotsPath, r.line, id)
		}
		seen[id] = true
		d.SlotRows = append(d.SlotRows, SlotRow{id, r.fields["location_id"]})
	}

	rows, err = readCSV(ordersPath, []string{"order_id", "order_date", "item"})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		day := r.fields["order_date"]
		if _, err := time.Parse("2006-01-02", day); err != nil {
			return nil, inputErr("%s line %d: bad date '%s'", ordersPath, r.line, day)
		}
		d.OrderLines = append(d.OrderLines, OrderLine{r.fields["order_id"], day, r.fields["item"]})
	}
	return d, nil
}
