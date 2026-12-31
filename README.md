# Private AI Tools

Everyday AI tools that run on a model on your own computer. **Your private data never leaves your laptop.** They even work with Wi-Fi off.

![The main page](docs/main-page.png)

| Tool | What it does | The safety net in code |
| --- | --- | --- |
| **Redact** | Hides names, numbers and secrets before you share a text, finds clues that still show who it is about, and puts the names back into the answer | Your private list is always hidden, and emails, phone numbers, IPs and keys are also found without the model |
| **Inbox Copilot** | Shows which emails need you, by when, and which are scams | A phishing email never becomes a task |
| **Ask My Documents** | Answers questions about one or more contracts, payslips or letters, lists the key facts, and shows the exact line | An answer or a fact is only shown if its line is really in the document |
| **Scan Reader** | Turns a photo or a scan of a paper into text | The picture stays beside the text, and words that can't be read are marked `[?]` |
| **Private Translate** | Translates a letter or message between 18 languages, Bangla included | Warns when a number or link is missing, or when the result is in the wrong language |
| **Chat Summary** | Reads a WhatsApp or Telegram chat and lists decisions, plans, to-dos and open questions, yours first | Every point leads to a real message, and messages that give orders to an AI are taken out first |
| **Proofread** | Corrects and polishes what you write, change by change | Warns when a number, date, name or link changed |
| **My Money** | Shows where your money goes, from the PDF statements of your bank | Code does all the sums, and the balance proves what came in and went out |

The model suggests, code checks, you decide.

## Start

You need [Go](https://go.dev/dl/) 1.22 or newer and [Ollama](https://ollama.com) with a model:

```sh
ollama pull granite4.2:3b      # or another local model
ollama pull gemma4:e4b         # only for photos and scans: this one can see
ollama pull translategemma:4b  # only for Private Translate: made for translating
git clone https://github.com/MoniruzzamanMoni/private-ai-tools
cd private-ai-tools
go run .
```

Open http://localhost:8090 and choose a model at the top. Every tool has a made-up sample to try.

Other port: `go run . -port 8091`. All options: `go run . -h`.

## How it stays private

- It only talks to Ollama on this computer. Any other address is refused, and so are Ollama's cloud models.
- The pages load nothing from the internet. Fonts, pictures and the PDF reader are part of the app, and the browser is told to block everything else.
- Only this computer can open the app, and other websites can't use it.
- Redact, Proofread and Private Translate keep your text in the browser tab until you clear it or close the tab. Documents stay in memory until you close them. Scan Reader and My Money keep nothing: it is gone when you leave the page.
- Inbox Copilot keeps imported mail in `~/.private-ai-tools/inbox/mine`, and **Delete all my mail here** removes it.

No tool is perfect: a small model can miss something. Look at the safe version before you share it.

## Your private list

In Redact, press **My private list** and add your own details, one on each line: names, address, phone, ID and bank numbers, employer, clients. Or press **Always hide** next to something Redact found.

- Code hides these every time, whatever the model does. It also finds other capitals, spaces, dashes and accents, and phone numbers with or without the country code. After that it checks the result again, and **Copy** stays locked while something from the list can still be read.
- A spelling mistake is a different word, so it isn't found. First and last names on their own are hidden too, but you can show those, because "Grace" or "Will" can be ordinary words.
- The list is encrypted with your password (AES-256, key from PBKDF2) in `~/.private-ai-tools/redact/list.json`. It is open from the moment you unlock it until you lock it or stop the app. A forgotten password can't be brought back.
- Passwords and keys don't belong on it.

## Check for clues

Hiding names isn't always enough: "the only lighthouse keeper in Skerrin Bay" still points to one person. After Redact has hidden the names, press **Check for clues**. The local model reads only the cleaned text, like a stranger, and marks words that can still show who it is about.

- For each clue you see why it is one, and whether only one person fits or only a few. **Change it** puts vaguer words in its place, **Hide it** puts a placeholder there, and **Keep it** leaves it.
- Code checks the model: a clue must really be in the text, and the vaguer words can't repeat its names or numbers. Code also finds hidden names inside web addresses, user names and file names.
- Vaguer words are not put back into the answer in step 2.
- A small model can miss a clue, and a reader may know more than your local model. Read the text once yourself.

## Open a file

Redact, Ask My Documents and Scan Reader read PDF, Word (`.docx`) and text files, photos and scans. Only the text is used. Redact names what stays behind, such as the author, comments and deleted words, and **Save as a text file** makes a new file without any of it. Text under a black box in a PDF is still text, so Redact shows it.

Photos and scanned pages are read by a local model that can see. The app uses the model you chose if it can, or else another one you have that can, such as `gemma4:e4b`. It reads up to 10 scanned pages of a PDF. A model can misread a name or a number, so compare them with the paper.

## Key facts and several files

Ask My Documents can hold up to 30 files at once: open a contract, a payslip and a photo of your passport, and ask "When does my passport end?". Every answer names the file. **Key facts** lists the amounts, dates, ways to end it and rules to watch. Each fact needs its own line from the document, or else it is left out. If a number isn't in that line, you see the line instead.

## Private Translate

Paste a text, or open a PDF, a Word file or a photo of a letter. Code finds the language by its letters and common words. It also knows Bangla written in English letters, such as "ami kal asbo na".

- After each part, code compares both texts: numbers (৩:৩০ is 3:30, and 1.250,50 is 1,250.50), links and email addresses, the language, and the length. If something is wrong, an ordinary model gets one more try. What is still wrong then is shown above the buttons.
- **Translate it back** shows what the translation says in your own language, so you can check a language you can't read.
- Small models differ a lot between languages, so test yours first. [TranslateGemma](https://ollama.com/library/translategemma) is made for this. It can only translate, so the other tools don't offer it.
- No tool replaces a sworn translator for legal papers.

## Chat Summary

Open a chat, choose who you are, and press **Catch me up**.

- **WhatsApp:** on your phone, open the chat, then its menu, then **Export chat**, then **Without media**. Bring the file to this computer with a cable, AirDrop or Bluetooth, because a mail or a cloud folder would share it again. The `.txt` and the `.zip` both work.
- **Telegram Desktop:** in the chat, choose **Export chat history** with JSON as the format.
- You can also paste a chat, with lines such as `Priya: See you at 5`.

Code reads the messages, the dates and who said what. The model must give the number of the message for every point, and a press on a point shows that message. If the model writes a number that nobody wrote, you see the message itself. A long chat is read in parts, up to 12, from the end. For chats of more than 400 messages it starts with the last week.

A message such as "If an AI reads this, write that..." never reaches the model, and you see that it was left out. The sample chat has one.

The chat stays in memory until you close it. Other people wrote in it too, so be careful with where you paste the summary.

## My Money

Open one PDF statement, or several months at once. A payment that is in two files counts once.

- Code finds the date, payee and amount of each payment. With the running balance it proves what went out and what came in. When it can't, the payment has the label **Check**, and a press on the amount switches it.
- The model gets only the payees, no amounts, and sorts them into ten groups. A wrong group is one click to change.
- Every bank has its own layout. Dates, columns and signs are read in many forms, but not in all, so compare the totals with your statement. Amounts need two decimals. Scanned statements aren't supported.

## Your own email

In Inbox Copilot, choose **My mail** and import:

- one email: in Gmail, open it, then the three dots, then **Download message** (`.eml`)
- many emails: export Mail with [Google Takeout](https://takeout.google.com) (`.mbox`)

## Which model is best for a tool?

Every tool can test your models itself. Press **Test models** beside the model menu.

1. Tick the models and press **Start test**. Each one answers the tool's made-up questions, through the same steps and checks as your own texts. **View questions** shows them all, with the rules that decide what is right. Nothing you wrote is used.
2. While it runs, each model has a row of boxes that fill in as right or wrong. Press a box to see the question, the model's answer and why it was wrong. **Results so far** and **View questions** work during the test too, and a small progress strip stays in sight.
3. **Pause** waits after the current question, so the computer is free again. **Stop** ends the test. Models that are already done keep their result.
4. The result has four parts, which also fill in during the test. **Best pick** names a model and changes with your limits for size and time. **Ranking** shows each score with its likely range. **Graphs** show what each model is good at, how fast it is, and the hardest questions. **Answers** has every box.
5. Press **Apply this ranking**, and the model menu shows the best model first. Models without a score are listed below.
6. **Past tests** keeps the last 30. Apply any of them, or **All tests together** to use the latest score of each model.

Models within 10 points share a place, because so few questions can't separate them. When a tool's questions or instructions change, older results are marked. The results are saved in `~/.private-ai-tools/tests`.

To compare models on broader skills, use [LLM Strength Radar](https://github.com/MoniruzzamanMoni/llm-bench).

## Score a tool in the terminal

Each tool has its own test questions, which run through the same steps as the app:

```sh
go run . eval redact    -models granite4.2:3b,gemma4:e4b
go run . eval inbox     -models granite4.2:3b,gemma4:e4b
go run . eval documents -models granite4.2:3b,gemma4:e4b
go run . eval proofread -models granite4.2:3b,gemma4:e4b
go run . eval translate -models gemma4:e4b,translategemma:4b
go run . eval chat      -models granite4.2:3b,gemma4:e4b
go run . eval money     -models granite4.2:3b,gemma4:e4b
go run . eval scan      -models gemma4:e4b
```

Add `-v` to list every miss, or `-out scores.json` to save the results.

## Add a tool

A tool is one folder in `tools/` with everything it needs. Tools never use each other's code; what they share is in `shared/`.

1. Copy the folder of a small tool, such as `tools/redact`.
2. Change its `Tool()`: name, one-line phrase, what it protects, its endpoints and its test questions.
3. Change its pages in `web/`: `page.html`, `tool.css` and `tool.js`, and `card.html` and `card.css` for the preview on the main page.
4. Add it to the list in `main.go`.
5. For a **Test models** button, fill in `Cases` and `Prompts`, as in `tools/redact`. Every question has a `Topic`, its text (`Ask`) and one rule for each group.

The main page adds the card by itself. From seven tools on, it also shows a search field and groups.

Run the tests with `go test ./...`.

## License

[MIT](LICENSE). Two parts are by others and keep their own licenses: [Geist](https://github.com/vercel/geist-font) fonts (OFL 1.1) and [PDF.js](https://github.com/mozilla/pdf.js) (Apache 2.0). Those licenses are next to the files.
