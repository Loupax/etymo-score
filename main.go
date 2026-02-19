package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
	"google.golang.org/genai"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/cmd/launcher"
	"google.golang.org/adk/cmd/launcher/full"
	"google.golang.org/adk/model/gemini"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"
)

// 1. Define Arguments and Results
type GetCountryArgs struct {
	Country string `json:"country" jsonschema:"The name of the country to fetch variations for"`
}

type GetCountryResult struct {
	Names []string `json:"names"`
}

// 2. Define a Struct to hold the Cache
type CountryRepo struct {
	mu    sync.RWMutex
	cache map[string][]string
}

// NewCountryRepo initializes the map
func NewCountryRepo() *CountryRepo {
	return &CountryRepo{
		cache: make(map[string][]string),
	}
}

const Model = "gemini-3-pro-preview"

func main() {
	ctx := context.Background()

	model, err := gemini.NewModel(ctx, Model, &genai.ClientConfig{
		APIKey: os.Getenv("GOOGLE_API_KEY"),
	})
	if err != nil {
		log.Fatalf("Failed to create model: %v", err)
	}

	// 3. Initialize the Repository
	repo := NewCountryRepo()

	// 4. Register the Method (repo.GetCountryVariations) instead of a standalone function
	langTool, err := functiontool.New(functiontool.Config{
		Name:        "GetCountryVariations",
		Description: "Fetches the variations a country name has among other countries",
	}, repo.GetCountryVariations)

	if err != nil {
		log.Fatalf("Failed registering language fetching tool: %v", err)
	}

	a, err := llmagent.New(llmagent.Config{
		Name:  "country_name_scorer",
		Model: model,
		Instruction: "Your goal is to calculate an Etymological Variation Score for a country. " +
			"1. Use the provided tool to fetch all known variations of the country's name. " +
			"2. Group these names by their 'Cognate' (common etymological root). " +
			"   - Names derived from the same linguistic ancestor must be in the same group (e.g., 'Spain', 'Espagne', and 'Spanien' all come from 'Hispania'). " +
			"   - Names from distinct roots must be in separate groups (e.g., 'Hungary' from 'Onogur' vs 'Magyarország' from 'Magyar'). " +
			"3. Count the number of unique etymological groups. " +
			"4. Return the final count as the score. Briefly explain your grouping logic in your final response.",
		Description: "A tool that calculates the language score of countries",
		Tools: []tool.Tool{
			langTool,
		},
	})
	if err != nil {
		log.Fatalf("Failed to create agent: %v", err)
	}

	config := &launcher.Config{
		AgentLoader: agent.NewSingleLoader(a),
	}

	l := full.NewLauncher()
	// Pass CLI args so you can run it conversationally
	if err = l.Execute(ctx, config, os.Args[1:]); err != nil {
		log.Fatalf("Run failed: %v\n\n%s", err, l.CommandLineSyntax())
	}
}

// 5. The Tool Logic (now a Method of CountryRepo)
func (r *CountryRepo) GetCountryVariations(ctx tool.Context, args GetCountryArgs) (GetCountryResult, error) {
	// --- CACHE CHECK ---
	r.mu.RLock()
	if cachedNames, found := r.cache[args.Country]; found {
		r.mu.RUnlock()
		fmt.Printf("[CACHE HIT] Returning saved data for %s\n", args.Country)
		return GetCountryResult{Names: cachedNames}, nil
	}
	r.mu.RUnlock()

	fmt.Printf("[CACHE MISS] Fetching from Wikidata for %s...\n", args.Country)
	// -------------------

	sparqlQuery := fmt.Sprintf(`
        SELECT DISTINCT ?label WHERE {
          ?country rdfs:label "%s"@en ;
                   wdt:P31 wd:Q6256 .
          ?country rdfs:label ?label .
        }`, args.Country)

	apiURL := "https://query.wikidata.org/sparql"
	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return GetCountryResult{}, err
	}

	q := req.URL.Query()
	q.Add("query", sparqlQuery)
	q.Add("format", "json")
	req.URL.RawQuery = q.Encode()

	req.Header.Set("User-Agent", "EtymologyScorerBot/1.0 (contact: kostas@loupax.com)")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return GetCountryResult{}, err
	}
	defer resp.Body.Close()

	var result struct {
		Results struct {
			Bindings []struct {
				Label struct {
					Value string `json:"value"`
				} `json:"label"`
			} `json:"bindings"`
		} `json:"results"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return GetCountryResult{}, err
	}

	uniqueMap := make(map[string]bool)
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

	for _, b := range result.Results.Bindings {
		raw := strings.ToLower(b.Label.Value)
		clean, _, _ := transform.String(t, raw)
		clean = strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) {
				return r
			}
			return -1
		}, clean)

		if clean != "" {
			uniqueMap[clean] = true
		}
	}

	var names []string
	for name := range uniqueMap {
		names = append(names, name)
	}

	// --- SAVE TO CACHE ---
	r.mu.Lock()
	r.cache[args.Country] = names
	r.mu.Unlock()
	// ---------------------

	return GetCountryResult{Names: names}, nil
}
