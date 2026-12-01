package tests

import (
	"slices"
	"strings"
	"unicode"

	"plumb.app/backend/internal/core"
	srccontract "plumb.app/backend/internal/source/contract"
)

// IsTestPath reports whether path is a test file by its name: *Tests.swift,
// test_*.py, *.test.ts, *_test.go, *_spec.rb, *Test.java, *_test.cpp, and the
// like. Only files of the language table can be test files.
func IsTestPath(path core.RepoPath) bool {
	lang, ok := srccontract.LanguageOf(path)
	if !ok {
		return false
	}
	stem := stemOf(path)
	low := strings.ToLower(stem)
	dirs := strings.Split(strings.ToLower(path.String()), "/")
	dirs = dirs[:len(dirs)-1]
	switch lang {
	case srccontract.Swift:
		return hasAnySuffix(stem, "Tests", "Test")
	case srccontract.Python:
		return strings.HasPrefix(low, "test_") || hasAnySuffix(low, "_test", "_tests")
	case srccontract.TypeScript, srccontract.TSX, srccontract.JavaScript:
		return strings.Contains(low, ".test") || strings.Contains(low, ".spec") ||
			hasAnySuffix(low, "_test", "_spec") || inDir(dirs, "__tests__")
	case srccontract.Go:
		return strings.HasSuffix(low, "_test")
	case srccontract.Rust:
		return hasAnySuffix(low, "_test", "_tests") || inDir(dirs, "tests")
	case srccontract.C, srccontract.CPP, srccontract.ObjectiveC:
		return strings.HasPrefix(low, "test_") || hasAnySuffix(low, "_test", "_tests") || hasAnySuffix(stem, "Tests", "Test")
	case srccontract.Java, srccontract.Kotlin, srccontract.Scala, srccontract.CSharp, srccontract.PHP:
		return hasAnySuffix(stem, "Tests", "Test", "Spec", "IT") || strings.HasPrefix(stem, "Test") && len(stem) > 4 && unicode.IsUpper(rune(stem[4]))
	case srccontract.Ruby:
		return strings.HasPrefix(low, "test_") || hasAnySuffix(low, "_test", "_spec")
	case srccontract.Dart, srccontract.Lua:
		return hasAnySuffix(low, "_test", "_spec")
	default:
		return false
	}
}

func stemOf(p core.RepoPath) string {
	b := p.Base()
	if i := strings.LastIndexByte(b, '.'); i > 0 {
		b = b[:i]
	}
	return b
}

func hasAnySuffix(s string, suffixes ...string) bool {
	for _, x := range suffixes {
		if strings.HasSuffix(s, x) && len(s) > len(x) {
			return true
		}
	}
	return false
}

func inDir(dirs []string, name string) bool {
	return slices.Contains(dirs, name)
}

// fileCandidate is the tested-name candidate of a test file: its name without
// the test marker (TrimActuatorTests.swift -> TrimActuator, test_frame.py ->
// frame, trim.test.ts -> trim). "" when nothing is left.
func fileCandidate(path core.RepoPath) string {
	s := stemOf(path)
	if i := strings.IndexAny(s, "."); i > 0 { // trim.test, can.spec
		s = s[:i]
	}
	return stripTestMarker(s)
}

// stripTestMarker removes a test prefix or suffix from a type, file or suite
// name: TrimActuatorTests -> TrimActuator, test_frame -> frame, TestFrame -> Frame.
func stripTestMarker(s string) string {
	low := strings.ToLower(s)
	switch {
	case strings.HasPrefix(low, "test_"):
		s = s[5:]
	case strings.HasPrefix(s, "Test") && len(s) > 4 && (unicode.IsUpper(rune(s[4])) || unicode.IsDigit(rune(s[4]))):
		s = s[4:]
	}
	for _, suf := range []string{"_tests", "_test", "_spec", "Tests", "Test", "Spec", "IT"} {
		if len(s) > len(suf) && strings.HasSuffix(s, suf) {
			if suf == "IT" && !unicode.IsLower(rune(s[len(s)-3])) {
				continue
			}
			s = s[:len(s)-len(suf)]
			break
		}
	}
	return strings.Trim(s, "_-. ")
}

// isTestContainer reports whether a type name reads as a test class.
func isTestContainer(name string) bool {
	return stripTestMarker(name) != name
}
