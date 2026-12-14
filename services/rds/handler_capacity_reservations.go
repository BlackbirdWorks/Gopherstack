package rds

import (
	"net/url"
)

type xmlAvailableCapacity struct {
	AvailabilityZone  string `xml:"AvailabilityZone"`
	AvailableCapacity int    `xml:"AvailableCapacity"`
}

type xmlCommitmentInfo struct {
	CommitmentEndDate                  string `xml:"CommitmentEndDate"`
	CommittedCapacityPerAvailabilityZn int    `xml:"CommittedCapacityPerAvailabilityZone"`
}

type xmlCapacityReservation struct {
	AvailableCapacities                 *xmlItems[xmlAvailableCapacity] `xml:"AvailableCapacityPerAvailabilityZoneList"`
	CommitmentInfo                      *xmlCommitmentInfo              `xml:"CommitmentInfo,omitempty"`
	TagList                             *xmlTagList                     `xml:"TagList,omitempty"`
	CreateDate                          string                          `xml:"CreateDate"`
	DBCapacityReservationArn            string                          `xml:"DBCapacityReservationArn"`
	DBCapacityReservationIdentifier     string                          `xml:"DBCapacityReservationIdentifier"`
	DBCapacityReservationName           string                          `xml:"DBCapacityReservationName"`
	DBInstanceClass                     string                          `xml:"DBInstanceClass"`
	EndDate                             string                          `xml:"EndDate,omitempty"`
	Engine                              string                          `xml:"Engine"`
	LicenseModel                        string                          `xml:"LicenseModel,omitempty"`
	StartDate                           string                          `xml:"StartDate,omitempty"`
	State                               string                          `xml:"State"`
	ReservedCapacityPerAvailabilityZone int                             `xml:"ReservedCapacityPerAvailabilityZone"`
}

func (h *Handler) toXMLCapacityReservation(r *DBCapacityReservation) xmlCapacityReservation {
	avail := make([]xmlAvailableCapacity, 0, len(r.AvailabilityZones))
	for i, az := range r.AvailabilityZones {
		avail = append(avail, xmlAvailableCapacity{AvailabilityZone: az, AvailableCapacity: r.Available[i]})
	}
	list := items("AvailableCapacityPerAvailabilityZone", avail)
	x := xmlCapacityReservation{
		AvailableCapacities:                 &list,
		CreateDate:                          fmtTime(r.CreateDate),
		DBCapacityReservationArn:            r.Arn,
		DBCapacityReservationIdentifier:     r.Identifier,
		DBCapacityReservationName:           r.Name,
		DBInstanceClass:                     r.InstanceClass,
		EndDate:                             fmtTime(r.EndDate),
		Engine:                              r.Engine,
		LicenseModel:                        r.LicenseModel,
		ReservedCapacityPerAvailabilityZone: r.CapacityPerAZ,
		StartDate:                           fmtTime(r.StartDate),
		State:                               r.State,
		TagList:                             xmlTags(h.Backend.ListTagsForResource(r.Arn)),
	}
	if !r.CommitmentEnd.IsZero() {
		x.CommitmentInfo = &xmlCommitmentInfo{
			CommitmentEndDate:                  fmtTime(r.CommitmentEnd),
			CommittedCapacityPerAvailabilityZn: r.CapacityPerAZ,
		}
	}

	return x
}

func (h *Handler) handleCreateDBCapacityReservation(vals url.Values) (any, error) {
	start, err := parseTimeParam(vals, "StartDate")
	if err != nil {
		return nil, err
	}
	end, err := parseTimeParam(vals, "EndDate")
	if err != nil {
		return nil, err
	}
	r, err := h.Backend.CreateDBCapacityReservation(CreateDBCapacityReservationInput{
		Name:               vals.Get("DBCapacityReservationName"),
		InstanceClass:      vals.Get("DBInstanceClass"),
		Engine:             vals.Get("Engine"),
		LicenseModel:       vals.Get("LicenseModel"),
		AvailabilityZones:  parseMultiValueParam(vals, "AvailabilityZones.AvailabilityZone"),
		CapacityPerAZ:      parseInt(vals.Get("CapacityPerAvailabilityZone")),
		CommitmentDuration: int64(parseInt(vals.Get("CommitmentDuration"))),
		StartDate:          start,
		EndDate:            end,
	})
	if err != nil {
		return nil, err
	}
	h.applyCreateTags(vals, r.Arn)

	return h.capacityResult("CreateDBCapacityReservation", r), nil
}

func (h *Handler) capacityResult(action string, r *DBCapacityReservation) *queryResult {
	return newQueryResult(action, nv("DBCapacityReservation", h.toXMLCapacityReservation(r)))
}

func (h *Handler) handleModifyDBCapacityReservation(vals url.Values) (any, error) {
	end, err := parseTimeParam(vals, "EndDate")
	if err != nil {
		return nil, err
	}
	r, err := h.Backend.ModifyDBCapacityReservation(ModifyDBCapacityReservationInput{
		Identifier:    vals.Get("DBCapacityReservationIdentifier"),
		CapacityPerAZ: parseInt(vals.Get("CapacityPerAvailabilityZone")),
		EndDateType:   vals.Get("EndDateType"),
		EndDate:       end,
	})
	if err != nil {
		return nil, err
	}

	return h.capacityResult("ModifyDBCapacityReservation", r), nil
}

func (h *Handler) handleCancelDBCapacityReservation(vals url.Values) (any, error) {
	r, err := h.Backend.CancelDBCapacityReservation(vals.Get("DBCapacityReservationIdentifier"))
	if err != nil {
		return nil, err
	}

	return h.capacityResult("CancelDBCapacityReservation", r), nil
}

func (h *Handler) handleDescribeDBCapacityReservations(vals url.Values) (any, error) {
	found, err := h.Backend.DescribeDBCapacityReservations(
		vals.Get("DBCapacityReservationIdentifier"), parseDescribeFilters(vals))
	if err != nil {
		return nil, err
	}
	members, marker, err := paginateDescribe(vals, found,
		lessByString(func(r DBCapacityReservation) string { return r.Identifier }),
		func(r DBCapacityReservation) xmlCapacityReservation { return h.toXMLCapacityReservation(&r) })
	if err != nil {
		return nil, err
	}

	return listResult("DescribeDBCapacityReservations", "DBCapacityReservations", "member", members, marker), nil
}
