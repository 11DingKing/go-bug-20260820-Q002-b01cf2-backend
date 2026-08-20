package domain

import "time"

type StepType string

const (
	DocTypePackingList   StepType = "packing_list"
	DocTypeSerialList    StepType = "serial_list"
	DocTypeQualityReport StepType = "quality_report"
)

type StepFormat string

const (
	DocFormatJSON StepFormat = "json"
	DocFormatCSV  StepFormat = "csv"
	DocFormatTXT  StepFormat = "txt"
)

type StepStatus string

const (
	DocStatusReceived  StepStatus = "received"
	DocStatusParsed    StepStatus = "parsed"
	DocStatusValidated StepStatus = "validated"
	DocStatusIsolated  StepStatus = "isolated"
	DocStatusMatched   StepStatus = "matched"
)

type Step struct {
	ID         string
	CohortID   string
	Type       StepType
	Format     StepFormat
	ContentRef string
	Checksum   string
	Status     StepStatus
	ParsedAt   *time.Time
	CreatedAt  time.Time
}

func (d *Step) IsParsed() bool {
	return d.Status == DocStatusParsed || d.Status == DocStatusValidated || d.Status == DocStatusMatched
}

func (d *Step) MarkParsed(at time.Time) {
	d.Status = DocStatusParsed
	d.ParsedAt = &at
}

func (d *Step) MarkValidated() {
	d.Status = DocStatusValidated
}

func (d *Step) MarkIsolated() {
	d.Status = DocStatusIsolated
}

func (d *Step) MarkMatched() {
	d.Status = DocStatusMatched
}

type ParsedRow struct {
	LineNumber       int    `json:"line_number"`
	SerialNumber     string `json:"serial_number"`
	PartCode         string `json:"part_code"`
	Quantity         int    `json:"quantity"`
	InspectionResult string `json:"inspection_result"`
	RawData          string `json:"raw_data,omitempty"`
}

func (r ParsedRow) IsValid() bool {
	if r.SerialNumber == "" {
		return false
	}
	if r.PartCode == "" {
		return false
	}
	if r.Quantity <= 0 {
		return false
	}
	return true
}

type ParsedStep struct {
	StepID   string
	CohortID string
	Type     StepType
	Rows     []ParsedRow
	Checksum string
}
