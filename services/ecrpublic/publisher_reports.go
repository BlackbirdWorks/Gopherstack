package ecrpublic

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/awsid"
)

const (
	reportGranularityWeekly  = "WEEKLY"
	reportGranularityMonthly = "MONTHLY"
	reportTypeSummary        = "SUMMARY"
	reportTypeTrends         = "TRENDS"

	reportRetention  = 365 * 24 * time.Hour
	reportDateLayout = "2006-01-02"
	daysPerWeek      = 7
)

func validateReportFilters(granularity, reportType string) error {
	if granularity != "" && granularity != reportGranularityWeekly && granularity != reportGranularityMonthly {
		return fmt.Errorf("%w: granularity must be WEEKLY or MONTHLY", ErrInvalidParameter)
	}

	if reportType != "" && reportType != reportTypeSummary && reportType != reportTypeTrends {
		return fmt.Errorf("%w: reportType must be SUMMARY or TRENDS", ErrInvalidParameter)
	}

	return nil
}

type reportPeriod struct {
	start, end time.Time
}

// reportPeriods returns the completed periods of the given granularity that
// overlap [from, now), oldest first.
func reportPeriods(granularity string, from, now time.Time) []reportPeriod {
	day := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	var (
		start time.Time
		next  func(time.Time) time.Time
	)

	if granularity == reportGranularityWeekly {
		start = day.AddDate(0, 0, -((int(day.Weekday()) + daysPerWeek - 1) % daysPerWeek))
		next = func(t time.Time) time.Time { return t.AddDate(0, 0, daysPerWeek) }
	} else {
		start = time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
		next = func(t time.Time) time.Time { return t.AddDate(0, 1, 0) }
	}

	var out []reportPeriod

	for end := next(start); !end.After(today); start, end = end, next(end) {
		out = append(out, reportPeriod{start: start, end: end.AddDate(0, 0, -1)})
	}

	return out
}

// syncReportsLocked generates the reports that have come due: one per
// report type for every completed period since the first premium repository
// was created, limited to the last 365 days. Caller must hold b.mu.
func (b *InMemoryBackend) syncReportsLocked(now time.Time) {
	for _, r := range b.reports.All() {
		if now.Sub(r.CreatedAt) > reportRetention {
			b.reports.Delete(r.ReportID)
		}
	}

	origin := b.earliestPremiumLocked()
	if origin.IsZero() {
		return
	}

	existing := make(map[string]bool)
	for _, r := range b.reports.All() {
		existing[reportNaturalKey(r.ReportType, r.Granularity, r.StartDate)] = true
	}

	for _, gran := range [...]string{reportGranularityWeekly, reportGranularityMonthly} {
		for _, p := range reportPeriods(gran, origin.UTC(), now.UTC()) {
			created := p.end.AddDate(0, 0, 1)
			if now.Sub(created) > reportRetention {
				continue
			}

			b.addPeriodReportsLocked(gran, p, created, existing)
		}
	}
}

func (b *InMemoryBackend) earliestPremiumLocked() time.Time {
	var origin time.Time

	for _, r := range b.repos.All() {
		if isPremium(r) && (origin.IsZero() || r.CreatedAt.Before(origin)) {
			origin = r.CreatedAt
		}
	}

	return origin
}

func (b *InMemoryBackend) addPeriodReportsLocked(
	gran string,
	p reportPeriod,
	created time.Time,
	existing map[string]bool,
) {
	for _, typ := range [...]string{reportTypeSummary, reportTypeTrends} {
		start := p.start.Format(reportDateLayout)
		if existing[reportNaturalKey(typ, gran, start)] {
			continue
		}

		b.reports.Put(&PublisherReport{
			ReportID:    awsid.New("report-"),
			ReportType:  typ,
			Granularity: gran,
			StartDate:   start,
			EndDate:     p.end.Format(reportDateLayout),
			CreatedAt:   created,
			SizeInBytes: b.reportSizeLocked(typ),
		})
	}
}

func reportNaturalKey(typ, gran, start string) string { return typ + "|" + gran + "|" + start }

// reportSizeLocked is the gzip-compressed CSV size for the images of every
// premium repository and its associated free repository. Pull counts are not
// tracked (there is no data plane), so every count is zero.
func (b *InMemoryBackend) reportSizeLocked(reportType string) int64 {
	var csv strings.Builder

	csv.WriteString("repository,image_digest,image_tags,pulls,version_checks")

	if reportType == reportTypeTrends {
		csv.WriteString(",country,cloud_provider,client,domain,company")
	}

	csv.WriteString("\n")

	for _, r := range b.repos.All() {
		if !isPremium(r) {
			continue
		}

		for _, name := range []string{r.RepositoryName, r.AssociatedRepositoryName} {
			for _, img := range b.imagesByRepo.Get(name) {
				tags := strings.Join(b.tagsForDigestLocked(name, img.ImageDigest), ";")
				fmt.Fprintf(&csv, "%s,%s,%s,0,0", name, img.ImageDigest, tags)

				if reportType == reportTypeTrends {
					csv.WriteString(",,,,,")
				}

				csv.WriteString("\n")
			}
		}
	}

	var buf bytes.Buffer

	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write([]byte(csv.String()))
	_ = zw.Close()

	return int64(buf.Len())
}

// ListPublisherReports lists reports, newest first, generating any that have come due.
func (b *InMemoryBackend) ListPublisherReports(granularity, reportType string) ([]*PublisherReport, error) {
	if err := validateReportFilters(granularity, reportType); err != nil {
		return nil, err
	}

	b.mu.Lock("ListPublisherReports")
	defer b.mu.Unlock()

	b.syncReportsLocked(time.Now())

	var out []*PublisherReport

	for _, r := range b.reports.All() {
		if (granularity == "" || r.Granularity == granularity) && (reportType == "" || r.ReportType == reportType) {
			cp := *r
			out = append(out, &cp)
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}

		return out[i].ReportID < out[j].ReportID
	})

	return out, nil
}

// GetDownloadURLForPublisherReport returns the download URL of a report. The
// report object is never uploaded anywhere, so the URL is a presign-shaped
// mock of the delivery.
func (b *InMemoryBackend) GetDownloadURLForPublisherReport(reportID string) (string, error) {
	b.mu.Lock("GetDownloadUrlForPublisherReport")
	defer b.mu.Unlock()

	b.syncReportsLocked(time.Now())

	r, ok := b.reports.Get(reportID)
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrPublisherReportNotFound, reportID)
	}

	return fmt.Sprintf("https://%s/publisher-reports/%s/%s.csv.gz", repositoryURIHost, b.accountID, r.ReportID), nil
}
