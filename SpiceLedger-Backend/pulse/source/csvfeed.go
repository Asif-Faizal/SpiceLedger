package source

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// CSVGradeFeed reads authorised grade-level CSV feeds dropped into a directory.
//
// Header (order free, case-insensitive):
//
//	date,auctioneer,grade,size,quantity_sold,price[,min_price,max_price,lots]
//
// price is the actual traded price for that grade/size; quantity_sold is the sold quantity it applies to.
// Each file is stored verbatim as a raw response and attributed as "csv:<file name>".
type CSVGradeFeed struct {
	Dir string
}

func (c *CSVGradeFeed) Name() string { return "csv" }

// FetchGrades reads every *.csv file and keeps rows within [from,to].
func (c *CSVGradeFeed) FetchGrades(ctx context.Context, from, to time.Time) (*Result, error) {
	res := &Result{Covered: true}
	if c.Dir == "" {
		return res, nil
	}
	files, err := filepath.Glob(filepath.Join(c.Dir, "*.csv"))
	if err != nil {
		return res, err
	}
	sort.Strings(files)
	var errs []error
	for _, f := range files {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		body, err := os.ReadFile(f)
		raw := Raw{Source: "csv:" + filepath.Base(f), Endpoint: "file://" + filepath.Base(f), Status: 200, Body: body, Err: err, FetchedAt: time.Now().UTC()}
		res.Raw = append(res.Raw, raw)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		rows, err := ParseGradeCSV(body, len(res.Raw)-1)
		if err != nil {
			res.Raw[len(res.Raw)-1].Err = err
			errs = append(errs, fmt.Errorf("%s: %w", filepath.Base(f), err))
			continue
		}
		for _, r := range rows {
			if inWindow(r.Date, from, to) {
				res.Grades = append(res.Grades, r)
			}
		}
	}
	return res, errors.Join(errs...)
}

// ParseGradeCSV parses one grade feed file.
func ParseGradeCSV(body []byte, rawIdx int) ([]GradePrice, error) {
	r := csv.NewReader(bytes.NewReader(body))
	r.TrimLeadingSpace = true
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, req := range []string{"date", "grade", "quantity_sold", "price"} {
		if _, ok := col[req]; !ok {
			return nil, fmt.Errorf("missing column %q", req)
		}
	}
	get := func(rec []string, name string) string {
		if i, ok := col[name]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	optDec := func(s string) (*decimal.Decimal, error) {
		if s == "" {
			return nil, nil
		}
		d, err := dec(s)
		return &d, err
	}
	var out []GradePrice
	for line := 2; ; line++ {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		g := GradePrice{Auctioneer: get(rec, "auctioneer"), ExternalGrade: get(rec, "grade"), ExternalSize: get(rec, "size"), RawIndex: rawIdx}
		t, err := time.Parse(dateLayout, get(rec, "date"))
		if err != nil {
			return nil, fmt.Errorf("line %d: invalid date", line)
		}
		g.Date = t.Format(dateLayout)
		if g.ExternalGrade == "" {
			return nil, fmt.Errorf("line %d: empty grade", line)
		}
		if g.QtySold, err = dec(get(rec, "quantity_sold")); err != nil || g.QtySold.IsNegative() {
			return nil, fmt.Errorf("line %d: invalid quantity_sold", line)
		}
		if g.Price, err = dec(get(rec, "price")); err != nil || !g.Price.IsPositive() {
			return nil, fmt.Errorf("line %d: invalid price", line)
		}
		if g.MinPrice, err = optDec(get(rec, "min_price")); err != nil {
			return nil, fmt.Errorf("line %d: invalid min_price", line)
		}
		if g.MaxPrice, err = optDec(get(rec, "max_price")); err != nil {
			return nil, fmt.Errorf("line %d: invalid max_price", line)
		}
		if l := get(rec, "lots"); l != "" {
			if g.Lots, err = strconv.Atoi(l); err != nil {
				return nil, fmt.Errorf("line %d: invalid lots", line)
			}
		}
		out = append(out, g)
	}
	return out, nil
}
