package main

import (
	"bufio"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

type Row [26]uint64

func main() {
	input := flag.String("in", "words_alpha.txt", "input word list (one word per line)")
	output := flag.String("out", "", "output CSV path default: stdout")
	maxLen := flag.Int("maxlen", 0, "max word length/positions to count 0 = no limit")
	minLen := flag.Int("minlen", 1, "minimum word length to include")
	strict := flag.Bool("strict", true, "if true: skip words containing non [a-z] after lowercasing if false: strip non [a-z]")
	direction := flag.String("direction", "start", "count positions from start or end (start|end)")
	flag.Parse()

	dir := strings.ToLower(*direction)
	if dir != "start" && dir != "end" {
		fatalf("invalid direction %q (use start or end)", *direction)
	}

	inputFile, err := os.Open(*input)
	if err != nil {
		fatalf("open input: %v", err)
	}
	defer inputFile.Close()

	var out io.Writer = os.Stdout
	if *output != "" {
		f, err := os.Create(*output)
		if err != nil {
			fatalf("create output: %v", err)
		}
		defer f.Close()
		out = f
	}

	counts, totals, wordsUsed, wordsSkipped, err := countPositional(inputFile, *minLen, *maxLen, *strict, dir)
	if err != nil {
		fatalf("counting: %v", err)
	}

	if err := writeCSV(out, counts, totals); err != nil {
		fatalf("write csv: %v", err)
	}

	fmt.Fprintf(os.Stderr, "done: used=%d skipped=%d positions=%d\n", wordsUsed, wordsSkipped, len(counts))
}

func countPositional(r io.Reader, minLen, maxLen int, strict bool, direction string) ([]Row, []uint64, uint64, uint64, error) {
	sc := bufio.NewScanner(r)
	// Allow long lines just in case some datasets have oddities
	buf := make([]byte, 0, 64*1024)
	sc.Buffer(buf, 1024*1024)

	var counts []Row
	var wordsUsed, wordsSkipped uint64

	for sc.Scan() {
		raw := strings.TrimSpace(sc.Text())
		if raw == "" {
			continue
		}
		s := strings.ToLower(raw)

		letters, ok := normalizeLetters(s, strict)
		if !ok {
			wordsSkipped++
			continue
		}

		if len(letters) < minLen {
			wordsSkipped++
			continue
		}

		if direction == "end" {
			reverseBytes(letters)
		}

		n := len(letters)
		if maxLen > 0 && n > maxLen {
			n = maxLen
		}

		for len(counts) < n {
			counts = append(counts, Row{})
		}

		for i := 0; i < n; i++ {
			idx := letters[i] - 'a'
			counts[i][idx]++
		}

		wordsUsed++
	}

	if err := sc.Err(); err != nil {
		return nil, nil, wordsUsed, wordsSkipped, err
	}

	totals := make([]uint64, len(counts))
	for i, row := range counts {
		var t uint64
		for _, c := range row {
			t += c
		}
		totals[i] = t
	}

	return counts, totals, wordsUsed, wordsSkipped, nil
}

func reverseBytes(b []byte) {
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
}

func normalizeLetters(s string, strict bool) ([]byte, bool) {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			b = append(b, c)
			continue
		}
		if strict {
			return nil, false
		}
	}
	if len(b) == 0 {
		return nil, false
	}
	return b, true
}

func writeCSV(w io.Writer, counts []Row, totals []uint64) error {
	cw := csv.NewWriter(w)
	defer cw.Flush()

	if err := cw.Write([]string{"position", "letter", "count", "total_at_position", "probability"}); err != nil {
		return err
	}

	for pos, row := range counts {
		total := totals[pos]
		for j, cnt := range row {
			var p float64
			if total > 0 {
				p = float64(cnt) / float64(total)
			}
			rec := []string{
				fmt.Sprintf("%d", pos+1),
				string(rune('a' + j)),
				fmt.Sprintf("%d", cnt),
				fmt.Sprintf("%d", total),
				fmt.Sprintf("%.10f", p),
			}
			if err := cw.Write(rec); err != nil {
				return err
			}
		}
	}

	return cw.Error()
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
