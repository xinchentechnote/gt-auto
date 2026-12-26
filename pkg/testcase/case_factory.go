package testcase

import (
	"fmt"
	"path/filepath"
	"strings"
)

// LoadTestCases load test cases by file path
// Supported formats: CSV and Excel (data in separate sheets), JSON (data inline).
func LoadTestCases(filePath string) ([]*TestCase, error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	var parser CaseParser

	switch ext {
	case ".csv":
		parser = &CSVCaseParser{FilePath: filePath}
	case ".json":
		parser = &JSONCaseParser{FilePath: filePath}
	case ".xlsx", ".xlsm":
		parser = &ExcelCaseParser{FilePath: filePath}
	// Legacy .xls is not supported by excelize; convert to .xlsx first.
	default:
		return nil, fmt.Errorf("unsupported file extension: %s", ext)
	}

	cases, err := parser.Parse()
	if err != nil {
		return nil, err
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("no test cases in %q", filePath)
	}
	for i, c := range cases {
		if len(c.Steps) == 0 {
			return nil, fmt.Errorf("case %d (%q) in %q has no steps", i+1, c.CaseID, filePath)
		}
	}
	return cases, nil
}
