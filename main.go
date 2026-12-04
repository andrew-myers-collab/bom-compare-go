// Command bom-compare-go compares two snapshots of a multi-level bill of material.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const usage = `usage: bom-compare-go <command> [options]

commands:
  check SNAP [--format text|json]
  compare OLD NEW [--top ITEM] [--multi] [--rollup] [--format text|csv|json|md] [--out FILE]
  where-used ITEM SNAP [--format text|json]
  explode SNAP --top ITEM [--format text|csv]
  demo
`

// errUsage marks a command line error. Its exit code is 2.
var errUsage = errors.New("usage error")

// helpRequested stops a command after the help text is printed.
var helpRequested = errors.New("help")

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one command and gives its exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		fmt.Fprintln(stderr, "error: a command is required")
		return 2
	}
	if args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, usage)
		return 0
	}
	commands := map[string]func([]string, io.Writer) (int, error){
		"check":      cmdCheck,
		"compare":    cmdCompare,
		"where-used": cmdWhereUsed,
		"explode":    cmdExplode,
		"demo":       cmdDemo,
	}
	command, ok := commands[args[0]]
	if !ok {
		fmt.Fprint(stderr, usage)
		fmt.Fprintf(stderr, "error: unknown command %q\n", args[0])
		return 2
	}
	code, err := command(args[1:], stdout)
	switch {
	case errors.Is(err, helpRequested):
		fmt.Fprint(stdout, usage)
		return 0
	case errors.Is(err, errUsage):
		fmt.Fprint(stderr, usage)
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	case err != nil:
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	return code
}

// options is a parsed command line: positional arguments, option values, and flags.
type options struct {
	pos    []string
	values map[string]string
	flags  map[string]bool
}

// parseArgs reads "--name value", "--name=value", and "--flag". choices lists the
// value options; a nil choice list accepts any value.
func parseArgs(args []string, choices map[string][]string, flags []string, positional ...string) (options, error) {
	o := options{values: map[string]string{}, flags: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			o.pos = append(o.pos, args[i+1:]...)
			break
		}
		if arg == "-h" || arg == "--help" {
			return o, helpRequested
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			o.pos = append(o.pos, arg)
			continue
		}
		name, value, hasValue := strings.Cut(arg, "=")
		if contains(flags, name) {
			if hasValue {
				return o, fmt.Errorf("%w: option %s takes no value", errUsage, name)
			}
			o.flags[name] = true
			continue
		}
		allowed, known := choices[name]
		if !known {
			return o, fmt.Errorf("%w: unknown option %s", errUsage, arg)
		}
		if !hasValue {
			if i+1 >= len(args) {
				return o, fmt.Errorf("%w: option %s needs a value", errUsage, name)
			}
			i++
			value = args[i]
		}
		if allowed != nil && !contains(allowed, value) {
			return o, fmt.Errorf("%w: option %s: invalid choice %q (choose from %s)",
				errUsage, name, value, strings.Join(allowed, ", "))
		}
		o.values[name] = value
	}
	if len(o.pos) < len(positional) {
		return o, fmt.Errorf("%w: missing argument %s", errUsage, strings.Join(positional[len(o.pos):], " "))
	}
	if len(o.pos) > len(positional) {
		return o, fmt.Errorf("%w: extra argument %s", errUsage, strings.Join(o.pos[len(positional):], " "))
	}
	return o, nil
}

func formatOf(o options, fallback string) string {
	if f, ok := o.values["--format"]; ok {
		return f
	}
	return fallback
}

func cmdCheck(args []string, stdout io.Writer) (int, error) {
	o, err := parseArgs(args, map[string][]string{"--format": {"text", "json"}}, nil, "SNAP")
	if err != nil {
		return 0, err
	}
	snap, err := loadSnapshot(o.pos[0])
	if err != nil {
		return 0, err
	}
	fmt.Fprint(stdout, renderCheck(snap, formatOf(o, "text")))
	if hasError(snap) {
		return 1, nil
	}
	return 0, nil
}

func requireAcyclic(s *Snapshot) error {
	if cycles := snapshotCycles(s); len(cycles) > 0 {
		return fmt.Errorf("%s has a cycle: %s", s.Path, cyclesText(cycles))
	}
	return nil
}

// compareSnapshots builds the compare result. It is shared by compare and demo.
func compareSnapshots(oldDir, newDir, top string, multi, roll bool) (*CompareResult, error) {
	before, err := loadSnapshot(oldDir)
	if err != nil {
		return nil, err
	}
	after, err := loadSnapshot(newDir)
	if err != nil {
		return nil, err
	}
	if multi || roll {
		for _, s := range []*Snapshot{before, after} {
			if err := requireAcyclic(s); err != nil {
				return nil, err
			}
		}
	}
	tops := roots(after)
	if top != "" {
		tops = []string{top}
		_, inOld := before.Items[top]
		_, inNew := after.Items[top]
		if !inOld && !inNew {
			return nil, fmt.Errorf("unknown item %s in both snapshots", top)
		}
	}
	result := &CompareResult{Old: before, New: after, Tops: tops, Multi: map[string][]Change{}}
	if multi {
		for _, t := range tops {
			if result.Multi[t], err = multiChanges(before, after, t); err != nil {
				return nil, err
			}
		}
	}
	if roll {
		for _, t := range tops {
			r, err := rollup(before, after, t)
			if err != nil {
				return nil, err
			}
			result.Rollups = append(result.Rollups, r)
		}
	}
	result.Single = singleLevel(before, after)
	return result, nil
}

func cmdCompare(args []string, stdout io.Writer) (int, error) {
	o, err := parseArgs(args, map[string][]string{
		"--top":    nil,
		"--format": {"text", "csv", "json", "md"},
		"--out":    nil,
	}, []string{"--multi", "--rollup"}, "OLD", "NEW")
	if err != nil {
		return 0, err
	}
	multi, roll := o.flags["--multi"], o.flags["--rollup"]
	result, err := compareSnapshots(o.pos[0], o.pos[1], o.values["--top"], multi, roll)
	if err != nil {
		return 0, err
	}
	text := renderCompare(result, formatOf(o, "text"), multi, roll)
	if out := o.values["--out"]; out != "" {
		if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
			return 0, fmt.Errorf("cannot write %s: %v", showPath(out), err)
		}
	} else {
		fmt.Fprint(stdout, text)
	}
	if result.ChangeCount() > 0 {
		return 1, nil
	}
	return 0, nil
}

func cmdWhereUsed(args []string, stdout io.Writer) (int, error) {
	o, err := parseArgs(args, map[string][]string{"--format": {"text", "json"}}, nil, "ITEM", "SNAP")
	if err != nil {
		return 0, err
	}
	snap, err := loadSnapshot(o.pos[1])
	if err != nil {
		return 0, err
	}
	used, err := whereUsed(snap, o.pos[0])
	if err != nil {
		return 0, err
	}
	fmt.Fprint(stdout, renderWhereUsed(snap, used, formatOf(o, "text")))
	return 0, nil
}

func cmdExplode(args []string, stdout io.Writer) (int, error) {
	o, err := parseArgs(args, map[string][]string{"--top": nil, "--format": {"text", "csv"}}, nil, "SNAP")
	if err != nil {
		return 0, err
	}
	top, ok := o.values["--top"]
	if !ok {
		return 0, fmt.Errorf("%w: option --top is required", errUsage)
	}
	snap, err := loadSnapshot(o.pos[0])
	if err != nil {
		return 0, err
	}
	rows, err := explode(snap, top)
	if err != nil {
		return 0, err
	}
	fmt.Fprint(stdout, renderExplode(snap, rows, formatOf(o, "text")))
	return 0, nil
}

// cmdDemo runs compare with --multi --rollup on the two sample revisions, then
// where-used of a shared screw. It exits 0 when both commands run.
func cmdDemo(args []string, stdout io.Writer) (int, error) {
	if _, err := parseArgs(args, nil, nil); err != nil {
		return 0, err
	}
	fmt.Fprintln(stdout, "$ compare samples/rev_a samples/rev_b --multi --rollup")
	code, err := cmdCompare([]string{"samples/rev_a", "samples/rev_b", "--multi", "--rollup"}, stdout)
	if err != nil {
		return 0, err
	}
	fmt.Fprintf(stdout, "(compare exit code %d: 1 means changes found)\n\n", code)
	fmt.Fprintln(stdout, "$ where-used DEMO-3001 samples/rev_b")
	if _, err := cmdWhereUsed([]string{"DEMO-3001", "samples/rev_b"}, stdout); err != nil {
		return 0, err
	}
	return 0, nil
}
