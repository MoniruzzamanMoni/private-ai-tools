# Private AI Tools

Everyday AI tools that run on a model on your own computer. **Your private data never leaves your laptop.** They even work with Wi-Fi off.

![The main page](docs/main-page.png)

| Tool | What it does | The safety net in code |
| --- | --- | --- |
| **Redact** | Hides names, numbers and secrets before you paste a text into a cloud AI, and puts them back into the answer | Emails, phone numbers, IPs and keys are also found without the model |
| **Inbox Copilot** | Shows which emails need you, by when, and which are scams | A phishing email never becomes a task |
| **Ask My Documents** | Answers questions about a contract or payslip and shows the exact line | An answer is only shown if its quote is really in the document |
| **Proofread** | Corrects and polishes what you write, change by change | Warns when a number, date, name or link changed |

The model suggests, code checks, you decide.

## Start

You need [Go](https://go.dev/dl/) 1.22 or newer and [Ollama](https://ollama.com) with a model:

```sh
ollama pull granite4.2:3b      # or another local model
git clone https://github.com/MoniruzzamanMoni/private-ai-tools
cd private-ai-tools
go run .
```

Open http://localhost:8090 and choose a model at the top. Every tool has a made-up sample to try.

Other port: `go run . -port 8091`. All options: `go run . -h`.

## How it stays private

- It only talks to Ollama, and to Strength Radar if you use it, on this computer. Any other address is refused, and so are Ollama's cloud models.
- The pages load nothing from the internet. Fonts, pictures and the PDF reader are part of the app, and the browser is told to block everything else.
- Only this computer can open the app, and other websites can't use it.
- Redact and Proofread keep your text in the browser tab until you clear it or close the tab. Documents stay in memory until you close them.
- Inbox Copilot keeps imported mail in `~/.private-ai-tools/inbox/mine`, and **Delete all my mail here** removes it.

No tool is perfect: a small model can miss something. Look at the safe version before you share it.

## Your own email

In Inbox Copilot, choose **My mail** and import:

- one email: in Gmail, open it, then the three dots, then **Download message** (`.eml`)
- many emails: export Mail with [Google Takeout](https://takeout.google.com) (`.mbox`)

## Which model is best for a tool?

Test your models with [LLM Strength Radar](https://github.com/MoniruzzamanMoni/llm-bench), which also runs on your computer. This works in Redact today; the other tools follow.

1. Start Radar: in its folder, `go run ./cmd/llm-bench`.
2. In Redact, press **Test models** beside the model menu. It copies Redact's 20 made-up questions and opens Radar. Nothing you wrote is in them.
3. In Radar, press **Paste**, then **Start**. The run uses Redact's own prompt and settings, and only models on your computer.
4. Back in Redact, the model menu shows the ranking. It stays there when Radar is closed.

Tested on another computer? Press **Save results** in Radar and drop the file anywhere on the tool's page, or press **Copy results** and paste it under **Import results**.

Radar tests the model's answer alone. The tools add their own checks, so a tool can do better than its model's score. Models within 10 points share a place, because 20 questions can't separate them.

## Score a tool in the terminal

Each tool has its own test questions, which run through the same steps as the app:

```sh
go run . eval redact    -models granite4.2:3b,gemma4:e4b
go run . eval inbox     -models granite4.2:3b,gemma4:e4b
go run . eval documents -models granite4.2:3b,gemma4:e4b
go run . eval proofread -models granite4.2:3b,gemma4:e4b
```

Add `-v` to list every miss, or `-out scores.json` to save the results.

## Add a tool

A tool is one folder in `tools/` with everything it needs. Tools never use each other's code; what they share is in `shared/`.

1. Copy the folder of a small tool, such as `tools/redact`.
2. Change its `Tool()`: name, one-line phrase, what it protects, its endpoints and its test questions.
3. Change its pages in `web/`: `page.html`, `tool.css` and `tool.js`, and `card.html` and `card.css` for the preview on the main page.
4. Add it to the list in `main.go`.
5. For a **Test models** button, give it a `Bench()`, as in `tools/redact/bench.go`.

The main page adds the card by itself. From seven tools on, it also shows a search field and groups.

Run the tests with `go test ./...`.

## License

[MIT](LICENSE). Two parts are by others and keep their own licenses: [Geist](https://github.com/vercel/geist-font) fonts (OFL 1.1) and [PDF.js](https://github.com/mozilla/pdf.js) (Apache 2.0). Those licenses are next to the files.
