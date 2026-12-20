package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/shyim/go-phplint"
)

var buildVersion = "dev"

type fileResult struct {
	path        string
	diagnostics []phplint.Diagnostic
	err         error
}

const maxRetainedReadBuf = 256 * 1024

var readBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 0, 8192)
		return &buf
	},
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("phplint", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var phpVersionValue string
	var showVersion bool
	flags.StringVar(&phpVersionValue, "php-version", "", "PHP minor version: 7.2 through 7.4 or 8.0 through 8.6")
	flags.BoolVar(&showVersion, "version", false, "print the phplint version")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: phplint --php-version <version> <file.php> [more.php ...]")
		flags.PrintDefaults()
	}

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if showVersion {
		_, _ = fmt.Fprintf(stdout, "phplint %s\n", buildVersion)
		return 0
	}
	if phpVersionValue == "" {
		_, _ = fmt.Fprintln(stderr, "phplint: --php-version is required")
		flags.Usage()
		return 2
	}

	phpVersion, err := phplint.ParseVersion(phpVersionValue)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "phplint: %v\n", err)
		return 2
	}

	paths := flags.Args()
	if len(paths) == 0 {
		_, _ = fmt.Fprintln(stderr, "phplint: at least one file is required")
		flags.Usage()
		return 2
	}

	results := lintFiles(paths, phpVersion)
	errorCount := 0
	failedFiles := 0
	operationalFailure := false
	versionStr := phpVersion.String()
	var outBuf []byte

	for _, result := range results {
		if result.err != nil {
			_, _ = fmt.Fprintf(stderr, "phplint: %s: %v\n", result.path, result.err)
			operationalFailure = true
			continue
		}
		if len(result.diagnostics) == 0 {
			continue
		}

		failedFiles++
		errorCount += len(result.diagnostics)
		if outBuf == nil {
			outBuf = make([]byte, 0, 512)
		}
		for _, diagnostic := range result.diagnostics {
			outBuf = append(outBuf, diagnostic.Filename...)
			outBuf = append(outBuf, ':')
			outBuf = strconv.AppendInt(outBuf, int64(diagnostic.Start.Line), 10)
			outBuf = append(outBuf, ':')
			outBuf = strconv.AppendInt(outBuf, int64(diagnostic.Start.Column), 10)
			outBuf = append(outBuf, ": PHP "...)
			outBuf = append(outBuf, versionStr...)
			outBuf = append(outBuf, ": "...)
			outBuf = append(outBuf, diagnostic.Message...)
			outBuf = append(outBuf, '\n')
			outBuf = appendSourceLine(outBuf, diagnostic)
		}
	}

	if errorCount > 0 {
		outBuf = strconv.AppendInt(outBuf, int64(errorCount), 10)
		outBuf = append(outBuf, " error(s) in "...)
		outBuf = strconv.AppendInt(outBuf, int64(failedFiles), 10)
		outBuf = append(outBuf, " file(s)\n"...)
		_, _ = stdout.Write(outBuf)
	}
	if operationalFailure {
		return 2
	}
	if errorCount > 0 {
		return 1
	}
	return 0
}

func appendSourceLine(dst []byte, diagnostic phplint.Diagnostic) []byte {
	line := diagnostic.SourceLine
	if line == "" {
		return dst
	}

	start := diagnostic.Start.Column
	if start < 1 || start > len(line)+1 {
		dst = append(dst, "    "...)
		dst = append(dst, line...)
		return append(dst, '\n')
	}

	width := 1
	if diagnostic.End.Line == diagnostic.Start.Line &&
		diagnostic.End.Column > start {
		width = diagnostic.End.Column - start
	}
	if remaining := len(line) - (start - 1); width > remaining && remaining > 0 {
		width = remaining
	}

	dst = append(dst, "    "...)
	dst = append(dst, line...)
	dst = append(dst, '\n')
	dst = append(dst, "    "...)
	// Reproduce tabs in the padding so the caret stays aligned.
	for index := range start - 1 {
		if line[index] == '\t' {
			dst = append(dst, '\t')
		} else {
			dst = append(dst, ' ')
		}
	}
	for range width {
		dst = append(dst, '^')
	}
	return append(dst, '\n')
}

func lintFiles(paths []string, version phplint.Version) []fileResult {
	results := make([]fileResult, len(paths))
	if len(paths) == 0 {
		return results
	}
	if len(paths) == 1 {
		bufPtr := readBufPool.Get().(*[]byte)
		results[0] = lintFileWithBuf(paths[0], version, bufPtr)
		putReadBuf(bufPtr)
		return results
	}

	jobs := runtime.GOMAXPROCS(0)
	if jobs > len(paths) {
		jobs = len(paths)
	}

	var next atomic.Int64
	runWorker := func() {
		bufPtr := readBufPool.Get().(*[]byte)
		for {
			index := int(next.Add(1) - 1)
			if index >= len(paths) {
				break
			}
			results[index] = lintFileWithBuf(paths[index], version, bufPtr)
		}
		putReadBuf(bufPtr)
	}

	var workers sync.WaitGroup
	workers.Add(jobs - 1)
	for range jobs - 1 {
		go func() {
			defer workers.Done()
			runWorker()
		}()
	}

	runWorker()
	workers.Wait()
	return results
}

func putReadBuf(bufPtr *[]byte) {
	if cap(*bufPtr) > maxRetainedReadBuf {
		*bufPtr = make([]byte, 0, 8192)
	} else {
		*bufPtr = (*bufPtr)[:0]
	}
	readBufPool.Put(bufPtr)
}

func lintFileWithBuf(path string, version phplint.Version, bufPtr *[]byte) fileResult {
	result := fileResult{path: path}

	source, err := readRegularFile(path, bufPtr)
	if err != nil {
		result.err = err
		return result
	}

	result.diagnostics, result.err = phplint.Lint(
		path,
		source,
		phplint.Options{PHPVersion: version},
	)
	return result
}
