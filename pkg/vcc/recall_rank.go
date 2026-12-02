package vcc

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const (
	bm25K1            = 1.2
	bm25B             = 0.75
	bm25RelativeFloor = 0.35
)

type scoredEntry struct {
	Entry Entry
	Score float64
}

// tokenize splits s into lowercase alphanumeric tokens.
func tokenize(s string) []string {
	s = strings.ToLower(s)
	return strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func entrySearchText(e Entry) string {
	if len(e.Tools) == 0 {
		return e.Role + "\n" + e.Text
	}
	return e.Role + "\n" + e.Text + "\n" + strings.Join(e.Tools, " ")
}

// bm25Search ranks entries using BM25 (k1=1.2, b=0.75) with OR-matched query
// terms, IDF weighting log((N-df+0.5)/(df+0.5)+1), a relative floor of 0.35
// of the top score, and deterministic tie-breaking by Entry.Index ascending.
func bm25Search(entries []Entry, query string) []scoredEntry {
	qTerms := tokenize(query)
	if len(qTerms) == 0 || len(entries) == 0 {
		return nil
	}

	// Deduplicate query terms while preserving order.
	seenQ := make(map[string]struct{}, len(qTerms))
	uniqueQ := make([]string, 0, len(qTerms))
	for _, t := range qTerms {
		if _, ok := seenQ[t]; !ok {
			seenQ[t] = struct{}{}
			uniqueQ = append(uniqueQ, t)
		}
	}

	n := len(entries)
	docTFs := make([]map[string]int, n)
	docLens := make([]int, n)
	df := make(map[string]int, len(uniqueQ))
	totalLen := 0

	for i, e := range entries {
		toks := tokenize(entrySearchText(e))
		docLens[i] = len(toks)
		totalLen += len(toks)
		tf := make(map[string]int, len(toks))
		for _, tok := range toks {
			tf[tok]++
		}
		docTFs[i] = tf
		for _, qt := range uniqueQ {
			if tf[qt] > 0 {
				df[qt]++
			}
		}
	}

	avgDL := float64(totalLen) / float64(n)
	if avgDL == 0 {
		avgDL = 1
	}

	var results []scoredEntry
	for i, e := range entries {
		score := 0.0
		dl := float64(docLens[i])
		tf := docTFs[i]
		for _, qt := range uniqueQ {
			freq := float64(tf[qt])
			if freq == 0 {
				continue
			}
			nDF := float64(df[qt])
			idf := math.Log((float64(n)-nDF+0.5)/(nDF+0.5) + 1.0)
			denom := freq + bm25K1*(1.0-bm25B+bm25B*(dl/avgDL))
			score += idf * (freq * (bm25K1 + 1.0)) / denom
		}
		if score > 0 {
			results = append(results, scoredEntry{Entry: e, Score: score})
		}
	}

	if len(results) == 0 {
		return nil
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return results[i].Entry.Index < results[j].Entry.Index
	})

	floor := results[0].Score * bm25RelativeFloor
	cut := len(results)
	for i, r := range results {
		if r.Score < floor {
			cut = i
			break
		}
	}
	return results[:cut]
}

// regexSearch compiles pattern and returns matching entries in entry order.
func regexSearch(entries []Entry, pattern string) ([]Entry, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	var matches []Entry
	for _, e := range entries {
		if re.MatchString(entrySearchText(e)) {
			matches = append(matches, e)
		}
	}
	return matches, nil
}
