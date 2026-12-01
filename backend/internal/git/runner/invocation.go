package runner

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"plumb.app/backend/internal/git/contract"
)

// contractEnv is the environment of §10.2 set on every git process, in this order. Its keys win over inherited
// values. askpass (per OS) is a program that always fails, so git and ssh can never ask for credentials.
var contractEnv = [][2]string{
	{"GIT_OPTIONAL_LOCKS", "0"},
	{"GIT_TERMINAL_PROMPT", "0"},
	{"GIT_NO_LAZY_FETCH", "1"},
	{"GIT_PAGER", "cat"},
	{"LC_ALL", "C"},
	{"GIT_ASKPASS", askpass},
	{"SSH_ASKPASS", askpass},
}

// streamingEnv is added for Records and sessions so git does not hold output back.
var streamingEnv = [2]string{"GIT_FLUSH", "1"}

// redirectingVars point git at another repository, index or object store than the one `-C` names (set, for example,
// when plumbd is started from a git hook). configInjectingVars carry `git -c` config from a parent git and could undo
// the contract's own -c flags (decisions/m2-02-config-env-strip.md). Both are removed from the inherited environment.
var (
	redirectingVars = []string{
		"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
		"GIT_COMMON_DIR", "GIT_CEILING_DIRECTORIES",
	}
	configInjectingVars = []string{"GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT"}
)

// stripped reports whether an inherited variable is removed. Keys compare case-insensitively, because Windows
// environment names are; on unix a lower-case GIT_DIR means nothing to git, so dropping it changes nothing.
func stripped(key string) bool {
	upper := strings.ToUpper(key)
	if slices.Contains(redirectingVars, upper) || slices.Contains(configInjectingVars, upper) {
		return true
	}
	if strings.HasPrefix(upper, "GIT_CONFIG_KEY_") || strings.HasPrefix(upper, "GIT_CONFIG_VALUE_") {
		return true
	}
	for _, kv := range contractEnv {
		if upper == kv[0] {
			return true
		}
	}
	return upper == streamingEnv[0]
}

// environment is the environment of one git process: inherited ("KEY=value" entries) minus the stripped variables,
// then the contract, then GIT_FLUSH=1 when streaming, then the TEST-ONLY overrides (sorted by key). Overrides replace
// any earlier entry with the same key, so every key appears once.
func environment(inherited []string, streaming bool, overrides map[string]string) []string {
	env := make([]string, 0, len(inherited)+len(contractEnv)+1+len(overrides))
	for _, kv := range inherited {
		key, _, _ := strings.Cut(kv, "=")
		if key == "" || stripped(key) || hasKey(overrides, key) {
			continue
		}
		env = append(env, kv)
	}
	for _, kv := range contractEnv {
		if !hasKey(overrides, kv[0]) {
			env = append(env, kv[0]+"="+kv[1])
		}
	}
	if streaming && !hasKey(overrides, streamingEnv[0]) {
		env = append(env, streamingEnv[0]+"="+streamingEnv[1])
	}
	for _, key := range slices.Sorted(maps.Keys(overrides)) {
		env = append(env, key+"="+overrides[key])
	}
	return env
}

func hasKey(overrides map[string]string, key string) bool {
	for k := range overrides {
		if strings.EqualFold(k, key) {
			return true
		}
	}
	return false
}

// arguments is the full argument list after the git executable:
// `-C <worktree> --no-pager -c core.quotepath=off -c color.ui=never -c log.showSignature=false
// [-c core.fsmonitor=false] -c maintenance.auto=false -c gc.auto=0 <command…>`. disableFsmonitor is false only when
// the user's own fsmonitor daemon already watches the worktree (FsmonitorPolicy).
func arguments(worktree string, disableFsmonitor bool, command []string) []string {
	args := make([]string, 0, 14+len(command))
	args = append(args, "-C", filepath.Clean(worktree), "--no-pager",
		"-c", "core.quotepath=off", "-c", "color.ui=never", "-c", "log.showSignature=false")
	if disableFsmonitor {
		args = append(args, "-c", "core.fsmonitor=false")
	}
	args = append(args, "-c", "maintenance.auto=false", "-c", "gc.auto=0")
	return append(args, command...)
}

// allowedConfig are the settings an Invocation may add with -c, and what each value must look like. They only tune
// how much git reads; none can write, run a program or reach the network.
var allowedConfig = map[string]*regexp.Regexp{
	// A file above the threshold is treated as binary by diff and numstat without its content being read.
	"core.bigFileThreshold": regexp.MustCompile(`^[0-9]{1,12}[kKmMgG]?$`),
	// A file of `<path> -diff` lines (or /dev/stdin, fed by the caller): git only reads it.
	"core.attributesFile": regexp.MustCompile(`^/[^\n\x00]*$`),
}

// configArguments renders Invocation.Config as sorted `-c key=value` pairs, refusing any key or value not allowed.
func configArguments(config map[string]string) ([]string, error) {
	var args []string
	for _, key := range slices.Sorted(maps.Keys(config)) {
		pattern, ok := allowedConfig[key]
		if !ok || !pattern.MatchString(config[key]) {
			return nil, fmt.Errorf("%w: git -c %s=%s", contract.ErrNotAllowed, key, config[key])
		}
		args = append(args, "-c", key+"="+config[key])
	}
	return args, nil
}
