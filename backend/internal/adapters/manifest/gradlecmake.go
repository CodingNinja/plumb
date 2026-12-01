package manifest

import (
	"regexp"
	"strings"
)

var (
	gradleJava = []*regexp.Regexp{
		regexp.MustCompile(`JavaLanguageVersion\.of\(\s*(\d+)\s*\)`),
		regexp.MustCompile(`jvmToolchain\(\s*(\d+)\s*\)`),
		regexp.MustCompile(`(?:sourceCompatibility|targetCompatibility)\s*=?\s*(?:JavaVersion\.VERSION_)?['"]?([\d._]+)['"]?`),
	}
	gradleKotlin = regexp.MustCompile(`kotlin\(\s*["']jvm["']\s*\)\s*version\s*["']([^"']+)["']|org\.jetbrains\.kotlin\.jvm["']?\s*\)?\s*version\s*["']([^"']+)["']`)
	gradleDep    = regexp.MustCompile(`\b(?:implementation|api|compileOnly|runtimeOnly|testImplementation|testRuntimeOnly|annotationProcessor|kapt|classpath)\s*\(?\s*["']([^"':\s]+):([^"':\s]+)(?::([^"'\s]+))?["']`)
	gradleInc    = regexp.MustCompile(`\binclude\s*\(?\s*((?:["'][^"']+["']\s*,?\s*)+)\)?`)
	quotedAny    = regexp.MustCompile(`["']([^"']+)["']`)
)

// parseGradle reads build.gradle(.kts) by pattern: Java and Kotlin versions,
// dependency coordinates and "include" modules (module roots).
func parseGradle(c *collector) {
	src := maskComments(c.n.Text, "//", true)
	for _, re := range gradleJava {
		if m := re.FindSubmatchIndex(src); m != nil {
			v := strings.ReplaceAll(string(src[m[2]:m[3]]), "_", ".")
			c.fact("java.version", v, c.lineAt(m[0]))
			break
		}
	}
	if m := gradleKotlin.FindSubmatchIndex(src); m != nil {
		a, b := m[2], m[3]
		if a < 0 {
			a, b = m[4], m[5]
		}
		c.fact("kotlin.version", string(src[a:b]), c.lineAt(m[0]))
	}
	for _, m := range gradleDep.FindAllSubmatchIndex(src, -1) {
		version := ""
		if m[6] >= 0 {
			version = string(src[m[6]:m[7]])
		}
		c.dep("maven", string(src[m[2]:m[3]])+":"+string(src[m[4]:m[5]]), version, c.lineAt(m[0]))
	}
	for _, m := range gradleInc.FindAllSubmatchIndex(src, -1) {
		line := c.lineAt(m[0])
		for _, q := range quotedAny.FindAllSubmatch(src[m[2]:m[3]], -1) {
			mod := strings.TrimPrefix(string(q[1]), ":")
			c.root(mod, strings.ReplaceAll(mod, ":", "/"), line)
		}
	}
}

var (
	cmakeCall  = regexp.MustCompile(`(?is)\b(cmake_minimum_required|project|add_library|add_executable|find_package|set)\s*\(([^()]*)\)`)
	cmakeStd   = regexp.MustCompile(`(?i)^CMAKE_CXX_STANDARD\s+(\d+)`)
	cmakeMinV  = regexp.MustCompile(`(?i)VERSION\s+([0-9][0-9.]*)`)
	cmakeNoDir = regexp.MustCompile(`(?i)\b(IMPORTED|ALIAS)\b`)
)

// parseCMake reads CMakeLists.txt by pattern: cmake_minimum_required, project,
// the C++ standard, find_package dependencies and add_library/add_executable
// targets, whose root is the directory of the file.
func parseCMake(c *collector) {
	src := maskComments(c.n.Text, "#", false)
	for _, m := range cmakeCall.FindAllSubmatchIndex(src, -1) {
		cmd := strings.ToLower(string(src[m[2]:m[3]]))
		args := strings.Fields(string(src[m[4]:m[5]]))
		line := c.lineAt(m[0])
		if len(args) == 0 {
			continue
		}
		switch cmd {
		case "cmake_minimum_required":
			if v := cmakeMinV.FindStringSubmatch(strings.Join(args, " ")); v != nil {
				c.fact("cmake.minimum", v[1], line)
			}
		case "project":
			c.fact("package.name", unquote(args[0]), line)
		case "set":
			if v := cmakeStd.FindStringSubmatch(strings.Join(args, " ")); v != nil {
				c.fact("cxx.standard", v[1], line)
			}
		case "find_package":
			version := ""
			if len(args) > 1 && args[1][0] >= '0' && args[1][0] <= '9' {
				version = args[1]
			}
			c.dep("cmake", args[0], version, line)
		default: // add_library, add_executable
			if !cmakeNoDir.MatchString(strings.Join(args[1:], " ")) {
				c.root(args[0], "", line)
			}
		}
	}
}
