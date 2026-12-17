package source

import (
	"context"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"
	"time"
)

// SpicesBoardName is the attribution for Spices Board India records.
const SpicesBoardName = "spicesboard"

// SpicesBoard reads the official Spices Board India small-cardamom auction report
// (auctioneer-wise lots, arrivals, sold quantity, max, min and average price).
// The page lists 10 sessions per page, newest first, selected with ?page=N.
// It is used to validate Spicesinfo and to supply the minimum price Spicesinfo lacks.
type SpicesBoard struct {
	URL      string
	HTTP     *HTTPClient
	MaxPages int
}

// NewSpicesBoard returns an adapter for the report URL.
func NewSpicesBoard(url string, client *HTTPClient) *SpicesBoard {
	return &SpicesBoard{URL: url, HTTP: client, MaxPages: 5}
}

func (s *SpicesBoard) Name() string { return SpicesBoardName }

var (
	sbRow  = regexp.MustCompile(`(?s)<tr[^>]*>(.*?)</tr>`)
	sbCell = regexp.MustCompile(`(?s)<td[^>]*>(.*?)</td>`)
	sbTag  = regexp.MustCompile(`<[^>]+>`)
)

// ParseSpicesBoard extracts auction sessions from one report page.
func ParseSpicesBoard(body []byte, rawIdx int) ([]Session, error) {
	var out []Session
	for _, row := range sbRow.FindAllStringSubmatch(string(body), -1) {
		cells := sbCell.FindAllStringSubmatch(row[1], -1)
		if len(cells) != 9 {
			continue
		}
		txt := make([]string, 9)
		for i, c := range cells {
			txt[i] = strings.TrimSpace(html.UnescapeString(sbTag.ReplaceAllString(c[1], "")))
		}
		t, err := time.Parse("02-Jan-2006", txt[1])
		if err != nil {
			continue // header row
		}
		s := Session{Date: t.Format(dateLayout), Auctioneer: txt[2], RawIndex: rawIdx}
		var lots int
		if _, err := fmt.Sscanf(strings.ReplaceAll(txt[3], ",", ""), "%d", &lots); err != nil {
			return nil, fmt.Errorf("%s lots %q", s.Date, txt[3])
		}
		s.Lots = lots
		if s.QtyArrived, err = dec(txt[4]); err != nil {
			return nil, fmt.Errorf("%s qty arrived: %w", s.Date, err)
		}
		if s.QtySold, err = dec(txt[5]); err != nil {
			return nil, fmt.Errorf("%s qty sold: %w", s.Date, err)
		}
		if s.MaxPrice, err = dec(txt[6]); err != nil {
			return nil, fmt.Errorf("%s max: %w", s.Date, err)
		}
		minP, err := dec(txt[7])
		if err != nil {
			return nil, fmt.Errorf("%s min: %w", s.Date, err)
		}
		s.MinPrice = &minP
		if s.AvgPrice, err = dec(txt[8]); err != nil {
			return nil, fmt.Errorf("%s avg: %w", s.Date, err)
		}
		out = append(out, s)
	}
	return out, nil
}

// FetchAuctions pages through the report until it passes from.
func (s *SpicesBoard) FetchAuctions(ctx context.Context, from, to time.Time) (*Result, error) {
	res := &Result{}
	var sessions []Session
	fromStr := from.Format(dateLayout)
	for page := 1; page <= s.MaxPages; page++ {
		url := s.URL
		if page > 1 {
			url = fmt.Sprintf("%s?page=%d", s.URL, page)
		}
		raw := s.HTTP.Get(ctx, SpicesBoardName, url, map[string]string{"Accept": "text/html"})
		res.Raw = append(res.Raw, raw)
		if raw.Err != nil {
			if page == 1 {
				return res, fmt.Errorf("spices board: %w", raw.Err)
			}
			break
		}
		rows, err := ParseSpicesBoard(raw.Body, len(res.Raw)-1)
		if err != nil {
			return res, err
		}
		if len(rows) == 0 {
			break
		}
		sessions = append(sessions, rows...)
		if rows[len(rows)-1].Date < fromStr {
			res.Covered = true
			break
		}
	}
	byDate := map[string][]Session{}
	for _, sess := range sessions {
		if inWindow(sess.Date, from, to) {
			byDate[sess.Date] = append(byDate[sess.Date], sess)
		}
	}
	for date, ss := range byDate {
		res.Days = append(res.Days, AggregateDay(date, ss, ss[0].RawIndex))
	}
	sort.Slice(res.Days, func(i, j int) bool { return res.Days[i].Date < res.Days[j].Date })
	return res, nil
}
