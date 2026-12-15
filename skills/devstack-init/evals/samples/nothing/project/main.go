package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	lines := flag.Bool("l", false, "count lines instead of words")
	flag.Parse()

	total := 0
	for _, path := range flag.Args() {
		f, err := os.Open(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			if *lines {
				total++
			} else {
				total += len(strings.Fields(scanner.Text()))
			}
		}
		f.Close()
	}
	fmt.Println(total)
}
