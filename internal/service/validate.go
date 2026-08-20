package service

import (
	"context"
	"fmt"
	"strings"

	"skillflow/internal/domain"
)

type ValidationService struct{}

func NewValidationService() *ValidationService {
	return &ValidationService{}
}

func (vs *ValidationService) ValidateStep(ctx context.Context, parsed *domain.ParsedStep) (*ValidationReport, error) {
	report := &ValidationReport{
		StepID:    parsed.StepID,
		TotalRows: len(parsed.Rows),
	}
	for _, row := range parsed.Rows {
		result := vs.validateRow(row)
		report.Results = append(report.Results, result)
		if result.IsValid {
			report.ValidRows++
		} else {
			report.InvalidRows++
		}
	}
	return report, nil
}

func (vs *ValidationService) validateRow(row domain.ParsedRow) ValidationResult {
	result := ValidationResult{
		RowNumber: row.LineNumber,
		IsValid:   true,
	}
	if row.SerialNumber == "" {
		result.IsValid = false
		result.Errors = append(result.Errors, "serial_number is empty")
	}
	if row.PartCode == "" {
		result.IsValid = false
		result.Errors = append(result.Errors, "part_code is empty")
	}
	if row.Quantity <= 0 {
		result.IsValid = false
		result.Errors = append(result.Errors, "quantity must be positive")
	}
	if row.InspectionResult != "" {
		normalized := strings.ToLower(row.InspectionResult)
		switch normalized {
		case "pass", "passed", "ok", "合格":
		case "fail", "failed", "ng", "不合格":
			result.IsValid = false
			result.Errors = append(result.Errors, "inspection_result indicates failure")
		default:
			result.IsValid = false
			result.Errors = append(result.Errors, fmt.Sprintf("unknown inspection_result: %s", row.InspectionResult))
		}
	}
	return result
}

func (vs *ValidationService) ExtractSerialNumbers(report *ValidationReport) []string {
	serials := make([]string, 0, report.ValidRows)
	for _, result := range report.Results {
		if result.IsValid {
			idx := result.RowNumber - 1
			if idx >= 0 && idx < len(report.Results) {
				serials = append(serials, vs.findSerialByRow(report, idx))
			}
		}
	}
	return serials
}

func (vs *ValidationService) findSerialByRow(report *ValidationReport, idx int) string {
	if idx < 0 || idx >= len(report.Results) {
		return ""
	}
	return ""
}

func (vs *ValidationService) DetermineOverallResult(report *ValidationReport) domain.ValidationResult {
	if report.InvalidRows == 0 && report.ValidRows > 0 {
		return domain.ValidationResultPassed
	}
	if report.InvalidRows > 0 && report.ValidRows > 0 {
		return domain.ValidationResultPartial
	}
	return domain.ValidationResultFailed
}
