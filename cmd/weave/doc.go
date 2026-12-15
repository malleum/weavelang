package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/malleum/weave/internal/docs"
)

// cmdDoc prints one name's card — a verb, a keyword, a hole, a type — with
// its type, a short example that runs, and the kinds of puzzle it is reached
// for. With no name it prints the puzzle cheat sheet, the other way round:
// the kind of puzzle first, and the verbs for it.
//
//	weave doc               the cheat sheet
//	weave doc through       one card
//	weave doc filter        no card by that name, so the names whose entry mentions it
//	weave doc -names        every name with a card, one per line, for an editor
func cmdDoc(args []string) error {
	fs := flag.NewFlagSet("doc", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	names := fs.Bool("names", false, "list every name that has a card")
	if err := fs.Parse(args); err != nil {
		return errReported
	}
	if *names {
		fmt.Println(strings.Join(docs.Names(), "\n"))
		return nil
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		fmt.Print(docs.Cheatsheet())
		return nil
	}
	if card, ok := docs.Card(query); ok {
		fmt.Print(card)
		return nil
	}
	related := docs.Related(query)
	if len(related) == 0 {
		fmt.Printf("nothing is called or about %q\n", query)
		return errReported
	}
	fmt.Printf("nothing is called %q; these mention it:\n\n", query)
	const most = 30
	for i, n := range related {
		if i == most {
			fmt.Printf("  and %d more: weave verbs %s\n", len(related)-most, query)
			break
		}
		fmt.Printf("  %-10s %s\n", n, docs.Brief(n))
	}
	return nil
}
