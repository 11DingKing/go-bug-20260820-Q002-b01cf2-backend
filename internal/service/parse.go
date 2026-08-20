package service

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"

	"skillflow/internal/domain"
	"skillflow/internal/store/shard"
)

type Parser interface {
	Parse(ctx context.Context, content []byte, docType domain.StepType) (*domain.ParsedStep, error)
}

type MultiFormatParser struct {
	shardReader *shard.Reader
	parsers     map[domain.StepFormat]StepFormatParser
}

type StepFormatParser interface {
	Parse(content []byte) ([]domain.ParsedRow, error)
}

func NewMultiFormatParser(shardReader *shard.Reader) *MultiFormatParser {
	p := &MultiFormatParser{
		shardReader: shardReader,
		parsers:     make(map[domain.StepFormat]StepFormatParser),
	}
	p.parsers[domain.DocFormatJSON] = &jsonParser{}
	p.parsers[domain.DocFormatCSV] = &csvParser{}
	p.parsers[domain.DocFormatTXT] = &txtParser{}
	return p
}

func (p *MultiFormatParser) Parse(ctx context.Context, content []byte, docType domain.StepType, format domain.StepFormat) (*domain.ParsedStep, error) {
	parser, ok := p.parsers[format]
	if !ok {
		return nil, fmt.Errorf("%w: unsupported format %q", domain.ErrStepMalformed, format)
	}
	rows, err := parser.Parse(content)
	if err != nil {
		return nil, fmt.Errorf("parse step: %w", err)
	}
	result := &domain.ParsedStep{
		Type: docType,
		Rows: rows,
	}
	return result, nil
}

func (p *MultiFormatParser) ParseFromShard(ctx context.Context, doc *domain.Step) (*domain.ParsedStep, error) {
	content, err := p.shardReader.ReadByStepID(ctx, doc.ContentRef, doc.ID)
	if err != nil {
		return nil, fmt.Errorf("read shard content: %w", err)
	}
	parsed, err := p.Parse(ctx, content.RawContent, doc.Type, doc.Format)
	if err != nil {
		return nil, fmt.Errorf("parse from shard: %w", err)
	}
	parsed.StepID = doc.ID
	parsed.CohortID = doc.CohortID
	parsed.Checksum = doc.Checksum
	return parsed, nil
}

type jsonParser struct{}

func (jp *jsonParser) Parse(content []byte) ([]domain.ParsedRow, error) {
	var rows []domain.ParsedRow
	if err := json.Unmarshal(content, &rows); err != nil {
		return nil, fmt.Errorf("json parse: %w", err)
	}
	for i := range rows {
		if rows[i].LineNumber == 0 {
			rows[i].LineNumber = i + 1
		}
	}
	return rows, nil
}

type csvParser struct{}

func (cp *csvParser) Parse(content []byte) ([]domain.ParsedRow, error) {
	reader := csv.NewReader(strings.NewReader(string(content)))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("csv parse: %w", err)
	}
	if len(records) < 2 {
		return nil, fmt.Errorf("%w: csv has no data rows", domain.ErrStepMalformed)
	}
	header := records[0]
	colMap := make(map[string]int)
	for i, h := range header {
		colMap[strings.ToLower(strings.TrimSpace(h))] = i
	}
	var rows []domain.ParsedRow
	for idx, record := range records[1:] {
		row := domain.ParsedRow{
			LineNumber: idx + 1,
			RawData:    strings.Join(record, ","),
		}
		if i, ok := colMap["serial_number"]; ok && i < len(record) {
			row.SerialNumber = strings.TrimSpace(record[i])
		}
		if i, ok := colMap["part_code"]; ok && i < len(record) {
			row.PartCode = strings.TrimSpace(record[i])
		}
		if i, ok := colMap["quantity"]; ok && i < len(record) {
			var qty int
			fmt.Sscanf(record[i], "%d", &qty)
			row.Quantity = qty
		}
		if i, ok := colMap["inspection_result"]; ok && i < len(record) {
			row.InspectionResult = strings.TrimSpace(record[i])
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type txtParser struct{}

func (tp *txtParser) Parse(content []byte) ([]domain.ParsedRow, error) {
	lines := strings.Split(strings.TrimSpace(string(content)), "\n")
	if len(lines) == 0 {
		return nil, fmt.Errorf("%w: empty txt step", domain.ErrStepMalformed)
	}
	var rows []domain.ParsedRow
	for idx, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.FieldsFunc(line, func(r rune) bool {
			return r == '|' || r == '\t'
		})
		row := domain.ParsedRow{
			LineNumber: idx + 1,
			RawData:    line,
		}
		if len(fields) >= 1 {
			row.SerialNumber = fields[0]
		}
		if len(fields) >= 2 {
			row.PartCode = fields[1]
		}
		if len(fields) >= 3 {
			fmt.Sscanf(fields[2], "%d", &row.Quantity)
		}
		if len(fields) >= 4 {
			row.InspectionResult = fields[3]
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type ValidationResult struct {
	RowNumber int
	IsValid   bool
	Errors    []string
}

type ValidationReport struct {
	StepID      string
	TotalRows   int
	ValidRows   int
	InvalidRows int
	Results     []ValidationResult
}
