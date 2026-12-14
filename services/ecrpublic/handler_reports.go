package ecrpublic

import (
	"context"
	"fmt"

	"github.com/blackbirdworks/gopherstack/pkgs/awstime"
	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/pkgs/page"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
)

func (h *Handler) buildReportOps() map[string]service.JSONOpFunc {
	return map[string]service.JSONOpFunc{
		"ListPublisherReports":             service.WrapOp(h.handleListPublisherReports),
		"GetDownloadUrlForPublisherReport": service.WrapOp(h.handleGetDownloadURLForPublisherReport),
	}
}

type publisherReportPeriodWire struct {
	EndDate   string `json:"endDate"`
	StartDate string `json:"startDate"`
}

// PublisherReportWire mirrors types.PublisherReport.
type PublisherReportWire struct {
	Period      publisherReportPeriodWire `json:"period"`
	ReportID    string                    `json:"reportId"`
	ReportType  string                    `json:"reportType"`
	Granularity string                    `json:"granularity"`
	CreatedAt   float64                   `json:"createdAt"`
	SizeInBytes int64                     `json:"sizeInBytes"`
}

type listPublisherReportsInput struct {
	Granularity string `json:"granularity,omitempty"`
	NextToken   string `json:"nextToken,omitempty"`
	ReportType  string `json:"reportType,omitempty"`
	MaxResults  int32  `json:"maxResults,omitempty"`
}

type listPublisherReportsOutput struct {
	NextToken string                `json:"nextToken,omitempty"`
	Reports   []PublisherReportWire `json:"reports"`
}

func (h *Handler) handleListPublisherReports(
	_ context.Context, in *listPublisherReportsInput,
) (*listPublisherReportsOutput, error) {
	reports, err := h.Backend.ListPublisherReports(in.Granularity, in.ReportType)
	if err != nil {
		return nil, err
	}

	if in.MaxResults != 0 && (in.MaxResults < 1 || in.MaxResults > maxDescribePageSize) {
		return nil, fmt.Errorf("%w: maxResults must be between 1 and %d", ErrInvalidParameter, maxDescribePageSize)
	}

	secret := "publisher-reports|" + in.ReportType + "|" + in.Granularity
	if in.NextToken != "" && page.DecodeHMACToken(in.NextToken, secret) == 0 {
		return nil, fmt.Errorf("%w: nextToken does not match the reportType and granularity of the request",
			ErrInvalidParameter)
	}

	pg := page.NewHMAC(reports, in.NextToken, secret, int(in.MaxResults), defaultDescribePageSize)

	out := make([]PublisherReportWire, 0, len(pg.Data))
	for _, r := range pg.Data {
		out = append(out, PublisherReportWire{
			CreatedAt:   awstime.Epoch(r.CreatedAt),
			Granularity: r.Granularity,
			Period:      publisherReportPeriodWire{EndDate: r.EndDate, StartDate: r.StartDate},
			ReportID:    r.ReportID,
			ReportType:  r.ReportType,
			SizeInBytes: r.SizeInBytes,
		})
	}

	return &listPublisherReportsOutput{Reports: out, NextToken: pg.Next}, nil
}

type getDownloadURLForPublisherReportInput struct {
	ReportID string `json:"reportId"`
}

type getDownloadURLForPublisherReportOutput struct {
	DownloadURL string `json:"downloadUrl"`
	ReportID    string `json:"reportId"`
}

func (h *Handler) handleGetDownloadURLForPublisherReport(
	ctx context.Context, in *getDownloadURLForPublisherReportInput,
) (*getDownloadURLForPublisherReportOutput, error) {
	url, err := h.Backend.GetDownloadURLForPublisherReport(in.ReportID)
	if err != nil {
		return nil, err
	}

	logger.Load(ctx).InfoContext(ctx, "ecrpublic: would presign the publisher report download", "reportId", in.ReportID)

	return &getDownloadURLForPublisherReportOutput{DownloadURL: url, ReportID: in.ReportID}, nil
}
