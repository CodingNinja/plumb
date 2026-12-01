package imports

// The modules left out as "the platform" rather than a dependency a decision could watch. Short lists on purpose:
// an unlisted platform module shows up as a dependency, which is honest (it is imported), just less useful.
var (
	swiftSystem = set("Foundation", "SwiftUI", "AppKit", "UIKit", "Combine", "os", "Darwin", "Dispatch", "XCTest",
		"Testing", "Observation", "SwiftData", "CoreData", "CoreGraphics", "CoreFoundation", "QuartzCore", "Cocoa",
		"Security", "Network", "OSLog", "UniformTypeIdentifiers", "WebKit", "AVFoundation", "Accessibility", "Swift",
		"_Concurrency", "Synchronization", "FoundationModels", "Glibc", "CoreServices", "ImageIO", "CoreText")
	nodeBuiltin = set("fs", "path", "os", "url", "util", "http", "https", "crypto", "events", "stream", "child_process",
		"assert", "buffer", "net", "readline", "zlib", "process", "worker_threads", "timers", "querystring", "dns", "tty")
	pyStdlib = set("os", "sys", "re", "json", "typing", "collections", "itertools", "functools", "pathlib", "subprocess",
		"logging", "datetime", "time", "math", "random", "dataclasses", "enum", "abc", "io", "argparse", "unittest",
		"shutil", "tempfile", "hashlib", "base64", "copy", "glob", "string", "textwrap", "threading", "asyncio",
		"contextlib", "traceback", "inspect", "uuid", "struct", "socket", "urllib", "http", "email", "csv", "sqlite3",
		"pickle", "decimal", "fractions", "statistics", "operator", "heapq", "bisect", "weakref", "types", "warnings",
		"platform", "signal", "queue", "multiprocessing", "concurrent", "zipfile", "tarfile", "gzip", "xml", "html",
		"pprint", "secrets", "shlex", "fnmatch", "difflib", "codecs", "locale", "gettext", "calendar", "__future__")
)

func set(xs ...string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}
