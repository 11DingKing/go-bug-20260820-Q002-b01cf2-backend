package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"skillflow/internal/domain"
)

func TestParseJSONFormat(t *testing.T) {
	parser := NewMultiFormatParser(nil)
	content := json.RawMessage(`[
		{"line_number":1,"serial_number":"SN001","part_code":"PC001","quantity":10,"inspection_result":"pass"},
		{"line_number":2,"serial_number":"SN002","part_code":"PC002","quantity":5,"inspection_result":"pass"}
	]`)
	result, err := parser.Parse(context.Background(), content, domain.DocTypeSerialList, domain.DocFormatJSON)
	require.NoError(t, err)
	assert.Len(t, result.Rows, 2)
	assert.Equal(t, "SN001", result.Rows[0].SerialNumber)
	assert.Equal(t, "PC001", result.Rows[0].PartCode)
	assert.Equal(t, 10, result.Rows[0].Quantity)
}

func TestParseCSVFormat(t *testing.T) {
	parser := NewMultiFormatParser(nil)
	content := []byte("serial_number,part_code,quantity,inspection_result\nSN001,PC001,10,pass\nSN002,PC002,5,pass")
	result, err := parser.Parse(context.Background(), content, domain.DocTypePackingList, domain.DocFormatCSV)
	require.NoError(t, err)
	assert.Len(t, result.Rows, 2)
	assert.Equal(t, "SN001", result.Rows[0].SerialNumber)
	assert.Equal(t, "PC002", result.Rows[1].PartCode)
	assert.Equal(t, 5, result.Rows[1].Quantity)
}

func TestParseTXTFormat(t *testing.T) {
	parser := NewMultiFormatParser(nil)
	content := []byte("SN001|PC001|10|pass\nSN002|PC002|5|pass")
	result, err := parser.Parse(context.Background(), content, domain.DocTypeSerialList, domain.DocFormatTXT)
	require.NoError(t, err)
	assert.Len(t, result.Rows, 2)
	assert.Equal(t, "SN001", result.Rows[0].SerialNumber)
	assert.Equal(t, 10, result.Rows[0].Quantity)
}

func TestParseUnsupportedFormat(t *testing.T) {
	parser := NewMultiFormatParser(nil)
	_, err := parser.Parse(context.Background(), []byte("data"), domain.DocTypePackingList, "xml")
	assert.Error(t, err)
}

func TestParseMalformedJSON(t *testing.T) {
	parser := NewMultiFormatParser(nil)
	_, err := parser.Parse(context.Background(), []byte("{bad json"), domain.DocTypePackingList, domain.DocFormatJSON)
	assert.Error(t, err)
}

func TestParseCSVEmptyStep(t *testing.T) {
	parser := NewMultiFormatParser(nil)
	_, err := parser.Parse(context.Background(), []byte("header_only"), domain.DocTypePackingList, domain.DocFormatCSV)
	assert.Error(t, err)
}

func TestValidationServiceValidRows(t *testing.T) {
	vs := NewValidationService()
	parsed := &domain.ParsedStep{
		Rows: []domain.ParsedRow{
			{LineNumber: 1, SerialNumber: "SN001", PartCode: "PC001", Quantity: 10, InspectionResult: "pass"},
			{LineNumber: 2, SerialNumber: "SN002", PartCode: "PC002", Quantity: 5, InspectionResult: "pass"},
		},
	}
	report, err := vs.ValidateStep(context.Background(), parsed)
	require.NoError(t, err)
	assert.Equal(t, 2, report.ValidRows)
	assert.Equal(t, 0, report.InvalidRows)
	assert.Equal(t, domain.ValidationResultPassed, vs.DetermineOverallResult(report))
}

func TestValidationServiceInvalidRows(t *testing.T) {
	vs := NewValidationService()
	parsed := &domain.ParsedStep{
		Rows: []domain.ParsedRow{
			{LineNumber: 1, SerialNumber: "", PartCode: "PC001", Quantity: 10, InspectionResult: "pass"},
			{LineNumber: 2, SerialNumber: "SN002", PartCode: "PC002", Quantity: 0, InspectionResult: "pass"},
			{LineNumber: 3, SerialNumber: "SN003", PartCode: "PC003", Quantity: 5, InspectionResult: "fail"},
		},
	}
	report, err := vs.ValidateStep(context.Background(), parsed)
	require.NoError(t, err)
	assert.Equal(t, 0, report.ValidRows)
	assert.Equal(t, 3, report.InvalidRows)
	assert.Equal(t, domain.ValidationResultFailed, vs.DetermineOverallResult(report))
}

func TestValidationServicePartialRows(t *testing.T) {
	vs := NewValidationService()
	parsed := &domain.ParsedStep{
		Rows: []domain.ParsedRow{
			{LineNumber: 1, SerialNumber: "SN001", PartCode: "PC001", Quantity: 10, InspectionResult: "pass"},
			{LineNumber: 2, SerialNumber: "", PartCode: "PC002", Quantity: 5, InspectionResult: "pass"},
		},
	}
	report, err := vs.ValidateStep(context.Background(), parsed)
	require.NoError(t, err)
	assert.Equal(t, 1, report.ValidRows)
	assert.Equal(t, 1, report.InvalidRows)
	assert.Equal(t, domain.ValidationResultPartial, vs.DetermineOverallResult(report))
}
