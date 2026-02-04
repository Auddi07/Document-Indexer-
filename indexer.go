//This project was developed with the assistance of an AI-based programming assistant.
// AI assistance was used to explain concepts, Go concurrency patterns,
// and review and debug code. All code was written and integrated 
// by the authors.
package main

import (
	"bufio"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
)

var splitRegex = regexp.MustCompile(`[^a-zA-Z']+`) 

type SearchEngine struct {
	index         map[string]map[string]struct{}
	docTermCounts map[string]map[string]int
	mu            sync.Mutex
}

type Result struct {
	Doc   string
	Score float64
}

func (se *SearchEngine) AddDocument(path string, terms map[string]int) {
	se.mu.Lock()
	defer se.mu.Unlock()

	se.docTermCounts[path] = terms

	for term := range terms {
		if _, ok := se.index[term]; !ok {
			se.index[term] = make(map[string]struct{})
		}
		se.index[term][path] = struct{}{}
	}
}

func (se *SearchEngine) IndexLookup(term string) []string {
	docs, ok := se.index[term]
	if !ok {
		return nil
	}

	result := make([]string, 0, len(docs))
	for doc := range docs {
		result = append(result, doc)
	}

	return result
}

func (se *SearchEngine) TermFrequency(term, doc string) float64 {
	terms, ok := se.docTermCounts[doc]
	if !ok {
		return 0
	}

	count := terms[term]
	if count == 0 {
		return 0
	}

	total := 0
	for _, c := range terms {
		total += c
	}

	return float64(count) / float64(total)
}

func (se *SearchEngine) InverseDocumentFrequency(term string) float64 {
	docs, ok := se.index[term]
	if !ok || len(docs) == 0 {
		return 0
	}

	N := len(se.docTermCounts)
	nt := len(docs)

	return math.Log(float64(N) / float64(nt))
}

func (se *SearchEngine) TfIdf(term, doc string) float64 {
	return se.TermFrequency(term, doc) * se.InverseDocumentFrequency(term)
}

func (se *SearchEngine) RelevanceLookup(term string) []Result {
	docs := se.IndexLookup(term)
	if len(docs) == 0 {
		return nil
	}

	results := make([]Result, 0, len(docs))
	for _, doc := range docs {
		score := se.TfIdf(term, doc)
		results = append(results, Result{doc, score})
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Score == results[j].Score {
			return results[i].Doc < results[j].Doc
		}
		return results[i].Score > results[j].Score
	})

	return results
}

func collectFiles(root string) ([]string, error) {
	var files []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

func parseFile(path string) (map[string]int, error) {
	counts := make(map[string]int)

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		words := splitRegex.Split(scanner.Text(), -1)
		for _, w := range words {
			if w == "" {
				continue
			}
			w = strings.ToLower(w)
			counts[w]++
		}
	}

	return counts, scanner.Err()
}

func MakeSearchEngine() *SearchEngine {
	return &SearchEngine{
		index:         make(map[string]map[string]struct{}),
		docTermCounts: make(map[string]map[string]int),
	}
}

func main() {
	maxOpenFiles := runtime.NumCPU()
	sem := make(chan struct{}, maxOpenFiles)
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run indexer.go <directory>")
		os.Exit(1)
	}
	root := os.Args[1]
	se := MakeSearchEngine()
	fmt.Println("indexing directory", root)

	files, err := collectFiles(root)
	if err != nil {
		panic(err)
	}

	fmt.Println("Found", len(files), "files")

	var wg sync.WaitGroup

	for _, file := range files {
		wg.Add(1)

		go func(path string) {
			defer wg.Done()

			sem <- struct{}{}
			terms, err := parseFile(path)
			<-sem

			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return
			}

			se.AddDocument(filepath.ToSlash(path), terms)
		}(file)
	}

	wg.Wait()
	// for _, file := range files {
	// 	terms, err := parseFile(file)
	// 	if err != nil {
	// 		fmt.Fprintf(os.Stderr, "Error parsing file")
	// 		continue
	// 	}
	// 	se.AddDocument(file, terms)
	// }



	scanner := bufio.NewScanner(os.Stdin)

	for scanner.Scan() {
		term := strings.ToLower(scanner.Text()) //Ensures case-insensitive searching

		results := se.RelevanceLookup(term)

		fmt.Printf("== %s (%d)\n", term, len(results))
		for _, r := range results {
			fmt.Printf("%s,%.6f\n", r.Doc, r.Score)
		}
	}
}
