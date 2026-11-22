//go:build audit

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Скрипт сканирует все .go-файлы на потенциальные SQL-инъекции:
//   - fmt.Sprintf с SQL-ключевыми словами
//   - string concatenation в SQL-запросах
//   - fmt.Sprintf для DDL (CREATE DATABASE, CREATE ROLE)
//
// Запуск: go run -tags audit scripts/audit/sql_injection_check.go ./internal/...

func main() {
	root := os.Args[1]
	if root == "" {
		root = "."
	}

	violations := []string{}

	sqlKeywords := regexp.MustCompile(`(?i)\b(SELECT|INSERT|UPDATE|DELETE|CREATE|DROP|ALTER|GRANT|REVOKE)\b`)
	sprintfPattern := regexp.MustCompile(`fmt\.Sprintf\(`)
	concatPattern := regexp.MustCompile(`\+\s*"`)

	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		lines := strings.Split(string(content), "\n")
		for i, line := range lines {
			// fmt.Sprintf с SQL-ключевыми словами
			if sprintfPattern.MatchString(line) && sqlKeywords.MatchString(line) {
				// Разрешённые паттерны: WHERE clause с $N placeholders
				if !strings.Contains(line, "$") && !strings.Contains(line, "RETURNING") {
					violations = append(violations,
						fmt.Sprintf("%s:%d: potential SQL injection: %s", path, i+1, strings.TrimSpace(line)))
				}
			}

			// String concatenation в SQL-контексте
			if concatPattern.MatchString(line) && sqlKeywords.MatchString(line) {
				violations = append(violations,
					fmt.Sprintf("%s:%d: string concat in SQL context: %s", path, i+1, strings.TrimSpace(line)))
			}
		}
		return nil
	})

	if len(violations) > 0 {
		fmt.Println("❌ SQL Injection audit FAILED:")
		for _, v := range violations {
			fmt.Println("  " + v)
		}
		os.Exit(1)
	}

	fmt.Println("✅ SQL Injection audit PASSED: no violations found")
}