// Private AI Tools: everyday AI tools that run on a model on this computer.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/MoniruzzamanMoni/private-ai-tools/shared/ai"
	"github.com/MoniruzzamanMoni/private-ai-tools/shared/app"
	"github.com/MoniruzzamanMoni/private-ai-tools/shared/score"
	"github.com/MoniruzzamanMoni/private-ai-tools/tools/chat"
	"github.com/MoniruzzamanMoni/private-ai-tools/tools/documents"
	"github.com/MoniruzzamanMoni/private-ai-tools/tools/inbox"
	"github.com/MoniruzzamanMoni/private-ai-tools/tools/money"
	"github.com/MoniruzzamanMoni/private-ai-tools/tools/proofread"
	"github.com/MoniruzzamanMoni/private-ai-tools/tools/redact"
	"github.com/MoniruzzamanMoni/private-ai-tools/tools/scan"
	"github.com/MoniruzzamanMoni/private-ai-tools/tools/translate"
)

// tools in the order of the main page. The first one gets the big card.
var tools = []app.Tool{
	redact.Tool(),
	inbox.Tool(),
	documents.Tool(),
	scan.Tool(),
	translate.Tool(),
	chat.Tool(),
	proofread.Tool(),
	money.Tool(),
}

func main() {
	var err error
	if len(os.Args) > 1 && os.Args[1] == "eval" {
		err = eval(os.Args[2:])
	} else {
		err = serve(os.Args[1:])
	}
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "private-ai-tools:", err)
		os.Exit(1)
	}
}

// ollamaURL follows OLLAMA_HOST the way Ollama itself does.
func ollamaURL() string {
	h := os.Getenv("OLLAMA_HOST")
	switch {
	case h == "" || strings.HasPrefix(h, "0.0.0.0"):
		return "http://localhost:11434"
	case strings.Contains(h, "://"):
		return h
	case !strings.Contains(h, ":"):
		return "http://" + h + ":11434"
	}
	return "http://" + h
}

func serve(args []string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	f := flag.NewFlagSet("private-ai-tools", flag.ContinueOnError)
	port := f.Int("port", 8090, "port on this computer")
	data := f.String("data", filepath.Join(home, ".private-ai-tools"), "where settings and imported mail are kept")
	addr := f.String("ollama", ollamaURL(), "Ollama address, on this computer only")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() > 0 {
		return fmt.Errorf("unknown command %q; there is only \"eval\"", f.Arg(0))
	}
	client, err := ai.New(*addr)
	if err != nil {
		return err
	}
	h, err := app.New(client, tools, *data)
	if err != nil {
		return err
	}
	// Only this computer can connect.
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return fmt.Errorf("%w (try another port, for example: -port 8091)", err)
	}
	fmt.Printf("Private AI Tools is open at http://localhost:%d (Ctrl+C to stop)\n", *port)
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() { <-ctx.Done(); srv.Close() }()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// eval scores models on one tool's test questions.
func eval(args []string) error {
	var ids []string
	for _, t := range tools {
		ids = append(ids, t.ID)
	}
	usage := fmt.Errorf("say which tool and models to score, for example:\n  private-ai-tools eval redact -models granite4.2:3b,gemma4:e4b\nTools: %s", strings.Join(ids, ", "))
	if len(args) == 0 {
		return usage
	}
	var tool *app.Tool
	for i := range tools {
		if tools[i].ID == args[0] {
			tool = &tools[i]
		}
	}
	if tool == nil {
		return usage
	}
	f := flag.NewFlagSet("private-ai-tools eval "+tool.ID, flag.ContinueOnError)
	models := f.String("models", "", "Ollama models to score, separated by commas")
	bench := f.String("bench", "", "inbox only: llm-bench's profiles/inbox-copilot folder or an exported bench file")
	verbose := f.Bool("v", false, "list every miss")
	out := f.String("out", "", "also save the results to this JSON file")
	addr := f.String("ollama", ollamaURL(), "Ollama address, on this computer only")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if *models == "" {
		return usage
	}
	if *bench != "" && tool.ID != "inbox" {
		return errors.New("-bench only works with inbox")
	}
	cases, err := tool.Cases(*bench)
	if err != nil {
		return err
	}
	client, err := ai.New(*addr)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var reports []*score.Report
	for _, name := range strings.Split(*models, ",") {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		if err := client.Allow(ctx, name); err != nil {
			return err
		}
		n := 0
		r, err := score.Run(ctx, &ai.Model{Client: client, Name: name}, cases, func(score.Answer) {
			n++
			fmt.Fprintf(os.Stderr, "\r%s: %d of %d", name, n, len(cases))
		})
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return err
		}
		reports = append(reports, r)
	}
	score.Print(os.Stdout, tool.Groups, reports, *verbose)
	if *out == "" {
		return nil
	}
	b, err := json.MarshalIndent(map[string]any{"tool": tool.ID, "date": time.Now().Format("2006-01-02"), "results": reports}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(*out, append(b, '\n'), 0o644)
}
