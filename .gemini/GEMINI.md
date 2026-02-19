# Project: Country Scorer

An AI agent that calculates an "Etymological Variation Score" for countries by analyzing name variations across different languages using Wikidata.

## Tech Stack
- **Language:** Go (1.24.4)
- **Frameworks/Libraries:**
  - `google.golang.org/adk`: For building the AI agent and tools.
  - `google.golang.org/genai`: For interacting with Gemini models.
  - `golang.org/x/text`: For string transformations and Unicode normalization.

## Coding Standards
- Follow standard Go conventions (`gofmt`, `go vet`).
- Ensure concurrency safety when modifying shared state (e.g., `CountryRepo` cache).
- Use `context.Context` for cancellation and timeouts in network requests.

## Key Commands
- **Build:** `go build -o country-scorer main.go`
- **Run:** `go run main.go`
- **Test:** `go test ./...`
- **Lint:** `go vet ./...`

## Environment Variables
- `GOOGLE_API_KEY`: Required for Gemini model access.

## Architecture
- `main.go`: Contains the entry point, agent definition, and tool implementation.
- `CountryRepo`: Handles Wikidata SPARQL queries and results caching.
- The agent uses `GetCountryVariations` tool to fetch data and then processes it via the LLM to calculate scores.
