package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/glamour"
	"github.com/joho/godotenv"
	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

const (
	colorReset  = "\033[0m"
	colorCyan   = "\033[36m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorRed    = "\033[31m"
	colorGray   = "\033[90m"
)

type ipAPIResponse struct {
	Status      string  `json:"status"`
	Country     string  `json:"country"`
	CountryCode string  `json:"countryCode"`
	Region      string  `json:"region"`
	RegionName  string  `json:"regionName"`
	City        string  `json:"city"`
	Zip         string  `json:"zip"`
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
	Timezone    string  `json:"timezone"`
	Query       string  `json:"query"`
}

type openMeteoResponse struct {
	Current struct {
		Time        string  `json:"time"`
		Temperature float64 `json:"temperature_2m"`
		WindSpeed   float64 `json:"wind_speed_10m"`
	} `json:"current"`
}

type openMeteoGeocodeResponse struct {
	Results []struct {
		Name      string  `json:"name"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		Country   string  `json:"country"`
	} `json:"results"`
}

type coingeckoPriceResponse map[string]struct {
	USD float64 `json:"usd"`
}

type fearGreedAPIResponse struct {
	Name string `json:"name"`
	Data []struct {
		Value               string `json:"value"`
		ValueClassification string `json:"value_classification"`
		Timestamp           string `json:"timestamp"`
		TimeUntilUpdate     string `json:"time_until_update"`
	} `json:"data"`
	Metadata struct {
		Error any `json:"error"`
	} `json:"metadata"`
}

type ToolCall struct {
	Name  string `json:"name"`
	Input string `json:"input"`
}

type ToolPlan struct {
	Tools []ToolCall `json:"tools"`
}

func normalizeMarkdown(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trimmed, "#") {
			for len(trimmed) > 0 && trimmed[0] == '#' {
				trimmed = trimmed[1:]
			}
			trimmed = strings.TrimLeft(trimmed, " \t")
			prefixLen := len(line) - len(strings.TrimLeft(line, " \t"))
			lines[i] = line[:prefixLen] + trimmed
		}
	}
	return strings.Join(lines, "\n")
}

func isWeatherQuery(input string) bool {
	l := strings.ToLower(input)
	return strings.Contains(l, "weather") ||
		strings.Contains(l, "temperature") ||
		strings.Contains(l, "cold") ||
		strings.Contains(l, "hot") ||
		strings.Contains(l, "rain")
}

func wantsClothingAdvice(input string) bool {
	l := strings.ToLower(input)
	return strings.Contains(l, "jacket") ||
		strings.Contains(l, "coat") ||
		strings.Contains(l, "what should i wear") ||
		strings.Contains(l, "wear today") ||
		strings.Contains(l, "what to wear") ||
		strings.Contains(l, "clothes") ||
		strings.Contains(l, "outfit")
}

func isCryptoPriceQuery(input string) bool {
	l := strings.ToLower(input)
	return (strings.Contains(l, "bitcoin") || strings.Contains(l, "btc") ||
		strings.Contains(l, "ethereum") || strings.Contains(l, "eth") ||
		strings.Contains(l, "avalanche") || strings.Contains(l, "avax") ||
		strings.Contains(l, "crypto")) &&
		(strings.Contains(l, "price") || strings.Contains(l, "worth") || strings.Contains(l, "usd") || strings.Contains(l, "dollar"))
}

func isFearGreedQuery(input string) bool {
	l := strings.ToLower(input)
	return strings.Contains(l, "fear and greed") ||
		strings.Contains(l, "fear & greed") ||
		(strings.Contains(l, "crypto") && strings.Contains(l, "sentiment"))
}

type coinTarget struct {
	ID      string
	Display string
}

func detectCoinIDs(input string) []coinTarget {
	l := strings.ToLower(input)
	var coins []coinTarget
	seen := map[string]bool{}

	if strings.Contains(l, "bitcoin") || strings.Contains(l, "btc") {
		if !seen["bitcoin"] {
			coins = append(coins, coinTarget{ID: "bitcoin", Display: "Bitcoin"})
			seen["bitcoin"] = true
		}
	}
	if strings.Contains(l, "ethereum") || strings.Contains(l, "eth") {
		if !seen["ethereum"] {
			coins = append(coins, coinTarget{ID: "ethereum", Display: "Ethereum"})
			seen["ethereum"] = true
		}
	}
	if strings.Contains(l, "avalanche") || strings.Contains(l, "avax") {
		if !seen["avalanche-2"] {
			coins = append(coins, coinTarget{ID: "avalanche-2", Display: "Avalanche (AVAX)"})
			seen["avalanche-2"] = true
		}
	}
	if strings.Contains(l, "binance") || strings.Contains(l, "bnb") {
		if !seen["binancecoin"] {
			coins = append(coins, coinTarget{ID: "binancecoin", Display: "Binance Coin (BNB)"})
			seen["binancecoin"] = true
		}
	}
	if len(coins) == 0 && strings.Contains(l, "crypto") {
		coins = append(coins, coinTarget{ID: "bitcoin", Display: "Bitcoin"})
	}

	return coins
}

func getLocation(ctx context.Context) (*ipAPIResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://ip-api.com/json/", nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var data ipAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	if data.Status != "success" {
		return nil, fmt.Errorf("ip-api.com lookup failed")
	}
	return &data, nil
}

func geocodeCity(ctx context.Context, name string) (*openMeteoGeocodeResponse, error) {
	base := "https://geocoding-api.open-meteo.com/v1/search"
	q := url.Values{}
	q.Set("name", name)
	q.Set("count", "1")
	endpoint := base + "?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var data openMeteoGeocodeResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	if len(data.Results) == 0 {
		return nil, fmt.Errorf("no location found for %q", name)
	}
	return &data, nil
}

func getCurrentWeather(ctx context.Context, lat, lon float64) (*openMeteoResponse, error) {
	url := fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%0.4f&longitude=%0.4f&current=temperature_2m,wind_speed_10m", lat, lon)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var data openMeteoResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	return &data, nil
}

func clothingSuggestion(temp float64) string {
	switch {
	case temp <= 5:
		return "It's very cold. Wear a heavy jacket or coat, warm layers, and maybe a hat and gloves."
	case temp <= 12:
		return "It's cool. A jacket or warm hoodie is a good idea."
	case temp <= 20:
		return "Mild weather. A light jacket or long sleeves should be enough."
	case temp <= 28:
		return "Warm. T‑shirt is fine, no jacket needed."
	default:
		return "It's hot. Wear very light clothing, stay hydrated, and avoid heavy layers."
	}
}

func normalizeCityName(ctx context.Context, client openai.Client, raw string) string {
	prompt := `You fix city names.
Return ONLY the corrected city name, with no extra words.
If you are not sure what the user meant, return an empty string.`

	msgs := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(prompt),
		openai.UserMessage(raw),
	}

	params := openai.ChatCompletionNewParams{
		Model:    "mistralai/devstral-2512:free",
		Messages: msgs,
	}

	resp, err := client.Chat.Completions.New(ctx, params)
	if err != nil || len(resp.Choices) == 0 {
		return ""
	}

	text := strings.TrimSpace(resp.Choices[0].Message.Content)
	if strings.Contains(text, "\n") {
		text = strings.SplitN(text, "\n", 2)[0]
	}
	return strings.TrimSpace(text)
}

func handleWeatherTool(ctx context.Context, client openai.Client, userInput string) (string, error) {
	fmt.Println(colorGray + "Using weather tool… (location + Open‑Meteo)" + colorReset)

	var (
		cityName    string
		displayCity string
		displayCtry string
		lat, lon    float64
	)

	lower := strings.ToLower(userInput)

	// First try pattern: "... in <city>"
	if idx := strings.Index(lower, " in "); idx != -1 {
		rest := strings.TrimSpace(userInput[idx+4:])
		if rest != "" {
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				cityName = fields[0]
			}
		}
	}

	// If still no city, try a simple heuristic: first non-stopword token
	if cityName == "" {
		stop := map[string]bool{
			"what": true, "whats": true, "what's": true,
			"is": true, "the": true, "today": true, "today's": true, "todays": true,
			"can": true, "u": true, "you": true, "tell": true, "me": true,
			"please": true, "current": true, "weather": true, "temperature": true,
			"like": true, "now": true, "in": true,
		}
		for _, tok := range strings.Fields(lower) {
			if !stop[tok] {
				cityName = tok
				break
			}
		}
	}

	if cityName != "" {
		geo, err := geocodeCity(ctx, cityName)
		if err == nil && len(geo.Results) > 0 {
			r := geo.Results[0]
			lat, lon = r.Latitude, r.Longitude
			displayCity, displayCtry = r.Name, r.Country
		} else {
			if fixed := normalizeCityName(ctx, client, cityName); fixed != "" && !strings.EqualFold(fixed, cityName) {
				geo2, err2 := geocodeCity(ctx, fixed)
				if err2 == nil && len(geo2.Results) > 0 {
					r := geo2.Results[0]
					lat, lon = r.Latitude, r.Longitude
					displayCity, displayCtry = r.Name, r.Country
				}
			}
		}
	}

	// Use IP-based location only when no usable city could be resolved
	if displayCity == "" {
		loc, err := getLocation(ctx)
		if err != nil {
			return "", err
		}
		displayCity, displayCtry = loc.City, loc.Country
		lat, lon = loc.Lat, loc.Lon
	}

	weather, err := getCurrentWeather(ctx, lat, lon)
	if err != nil {
		return "", err
	}

	temp := weather.Current.Temperature
	wind := weather.Current.WindSpeed

	if wantsClothingAdvice(userInput) {
		suggestion := clothingSuggestion(temp)
		return fmt.Sprintf(
			"Current weather in %s, %s: %.1f°C, wind %.1f m/s.\n\nClothing suggestion: %s",
			displayCity, displayCtry, temp, wind, suggestion,
		), nil
	}

	return fmt.Sprintf(
		"Current weather in %s, %s: %.1f°C, wind %.1f m/s.",
		displayCity, displayCtry, temp, wind,
	), nil
}

func getCryptoPrices(ctx context.Context, coinIDs []string) (map[string]float64, error) {
	if len(coinIDs) == 0 {
		return map[string]float64{}, nil
	}
	idParam := strings.Join(coinIDs, ",")
	url := fmt.Sprintf("https://api.coingecko.com/api/v3/simple/price?ids=%s&vs_currencies=usd", idParam)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var data coingeckoPriceResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(data))
	for id, v := range data {
		out[id] = v.USD
	}
	return out, nil
}

func getFearGreedIndex(ctx context.Context) (value string, classification string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.alternative.me/fng/?limit=1", nil)
	if err != nil {
		return "", "", err
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	var data fearGreedAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", "", err
	}
	if len(data.Data) == 0 {
		return "", "", fmt.Errorf("no Fear & Greed data")
	}
	entry := data.Data[0]
	return entry.Value, entry.ValueClassification, nil
}

func handleCryptoTool(ctx context.Context, input string) (string, error) {
	fmt.Println(colorGray + "Using crypto price tool… (CoinGecko)" + colorReset)
	coins := detectCoinIDs(input)
	if len(coins) == 0 {
		return "", fmt.Errorf("no supported coins mentioned")
	}

	ids := make([]string, 0, len(coins))
	for _, c := range coins {
		ids = append(ids, c.ID)
	}
	priceMap, err := getCryptoPrices(ctx, ids)
	if err != nil {
		return "", err
	}

	var parts []string
	for _, c := range coins {
		p, ok := priceMap[c.ID]
		if !ok {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s current price: $%.2f USD (via CoinGecko).", c.Display, p))
	}
	if len(parts) == 0 {
		return "", fmt.Errorf("no prices returned for requested coins")
	}

	return strings.Join(parts, "\n"), nil
}

func handleFearGreedTool(ctx context.Context) (string, error) {
	fmt.Println(colorGray + "Using Fear & Greed Index tool…" + colorReset)
	value, classification, err := getFearGreedIndex(ctx)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf(
		"Crypto market sentiment (Fear & Greed Index): %s/100 – %s.",
		value, classification,
	), nil
}

func extractJSON(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```json") {
		start := strings.Index(text, "```json") + 7
		end := strings.Index(text[start:], "```")
		if end != -1 {
			return strings.TrimSpace(text[start : start+end])
		}
	}
	if strings.HasPrefix(text, "```") {
		start := strings.Index(text, "```") + 3
		end := strings.Index(text[start:], "```")
		if end != -1 {
			return strings.TrimSpace(text[start : start+end])
		}
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start != -1 && end != -1 && end > start {
		return text[start : end+1]
	}
	return text
}

func planTools(ctx context.Context, client openai.Client, model, userInput string) (*ToolPlan, error) {
	systemPrompt := `You are a tool selector. Return ONLY valid JSON, no other text.

Available tools:
- "weather": Get weather for a location. Input: user's full question.
- "crypto": Get crypto prices (bitcoin/btc, ethereum/eth, avalanche/avax, binance/bnb). Input: user's full question.
- "fear_greed": Get crypto Fear & Greed Index. Input: "" (empty string).

Return JSON format:
{"tools":[{"name":"weather","input":"..."},{"name":"crypto","input":"..."},{"name":"fear_greed","input":""}]}

If no tools needed, return: {"tools":[]}`

	msgs := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(systemPrompt),
		openai.UserMessage(userInput),
	}

	params := openai.ChatCompletionNewParams{
		Model:    model,
		Messages: msgs,
	}

	resp, err := client.Chat.Completions.New(ctx, params)
	if err != nil {
		return nil, err
	}

	rawText := strings.TrimSpace(resp.Choices[0].Message.Content)
	if rawText == "" {
		return &ToolPlan{Tools: []ToolCall{}}, nil
	}

	jsonText := extractJSON(rawText)
	var plan ToolPlan
	if err := json.Unmarshal([]byte(jsonText), &plan); err != nil {
		return &ToolPlan{Tools: []ToolCall{}}, nil
	}

	return &plan, nil
}

func main() {
	if err := godotenv.Load(".env"); err != nil {
		fmt.Println(colorYellow + "⚠  Could not find .env file – make sure OPENROUTER_API_KEY is set." + colorReset)
	}

	apiKey := os.Getenv("OPENROUTER_API_KEY")
	if strings.TrimSpace(apiKey) == "" {
		fmt.Println(colorRed + "✖ OPENROUTER_API_KEY is missing." + colorReset)
		fmt.Println(colorGray + "   Set it in a .env file or your environment, then run again." + colorReset)
		os.Exit(1)
	}

	baseURL := "https://openrouter.ai/api/v1"
	model := "x-ai/grok-code-fast-1"

	client := openai.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey(apiKey),
	)
	ctx := context.Background()

	messages := []openai.ChatCompletionMessageParamUnion{}

	fmt.Println(colorCyan + "────────────────────────────────────────────" + colorReset)
	fmt.Println(colorCyan + "  OpenRouter Chat CLI" + colorReset)
	fmt.Println(colorGray + "  Model: " + model + colorReset)
	fmt.Println(colorGray + "  Commands: /help  /clear  /exit" + colorReset)
	fmt.Println(colorCyan + "────────────────────────────────────────────" + colorReset)

	scanner := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print(colorGreen + "You » " + colorReset)
		if !scanner.Scan() {
			fmt.Println()
			break
		}

		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		if strings.HasPrefix(input, "/") {
			switch input {
			case "/e", "/q":
				fmt.Println(colorGray + "Goodbye! 👋" + colorReset)
				return
			case "/c":
				fmt.Print("\033[2J\033[H")
			case "/h":
				fmt.Println(colorCyan + "Commands:" + colorReset)
				fmt.Println(colorGray + "  /h   Show this help" + colorReset)
				fmt.Println(colorGray + "  /c   Clear the screen" + colorReset)
				fmt.Println(colorGray + "  /e   Quit the application" + colorReset)
				fmt.Println(colorCyan + "Tools:" + colorReset)
				fmt.Println(colorGray + "  Ask about weather or clothing to use IP + Open‑Meteo" + colorReset)
				fmt.Println(colorGray + "  Ask about Bitcoin/Ethereum/AVAX/BNB price to use CoinGecko" + colorReset)
				fmt.Println(colorGray + "  Ask about Fear and Greed Index or crypto sentiment" + colorReset)
			default:
				fmt.Println(colorYellow + "Unknown command. Type /h for a list of commands." + colorReset)
			}
			continue
		}

		messages = append(messages, openai.UserMessage(input))

		plan, err := planTools(ctx, client, model, input)
		if err != nil {
			fmt.Println(colorRed + "✖ Tool planning error: " + err.Error() + colorReset)
		} else if plan != nil && len(plan.Tools) > 0 {
			var toolOutputs []string

			for _, tc := range plan.Tools {
				switch tc.Name {
				case "weather":
					out, err := handleWeatherTool(ctx, client, tc.Input)
					if err != nil {
						toolOutputs = append(toolOutputs, "Weather tool error: "+err.Error())
					} else {
						toolOutputs = append(toolOutputs, out)
					}
				case "crypto":
					out, err := handleCryptoTool(ctx, tc.Input)
					if err != nil {
						toolOutputs = append(toolOutputs, "Crypto price tool error: "+err.Error())
					} else {
						toolOutputs = append(toolOutputs, out)
					}
				case "fear_greed":
					out, err := handleFearGreedTool(ctx)
					if err != nil {
						toolOutputs = append(toolOutputs, "Fear & Greed tool error: "+err.Error())
					} else {
						toolOutputs = append(toolOutputs, out)
					}
				}
			}

			if len(toolOutputs) > 0 {
				summary := strings.Join(toolOutputs, "\n\n")
				messages = append(messages, openai.AssistantMessage(
					"Here is data from external tools related to the last user question:\n\n"+
						summary+
						"\n\nUsing only this data and the conversation so far, answer the user's question in natural language. Do not repeat this block verbatim and do not mention tools.",
				))
			}
		}

		params := openai.ChatCompletionNewParams{
			Model:    model,
			Messages: messages,
		}

		fmt.Println(colorGray + "… thinking …" + colorReset)

		response, err := client.Chat.Completions.New(ctx, params)
		if err != nil {
			fmt.Println(colorRed + "✖ Error from API: " + err.Error() + colorReset)
			continue
		}

		raw := strings.TrimSpace(response.Choices[0].Message.Content)
		if raw == "" {
			fmt.Println(colorYellow + "(no response from model)" + colorReset)
			continue
		}

		clean := normalizeMarkdown(raw)

		rendered, err := glamour.Render(clean, "dark")
		if err != nil {
			fmt.Println(colorCyan + "Assistant »" + colorReset)
			fmt.Println(clean)
			fmt.Println()
		} else {
			fmt.Println(colorCyan + "Assistant »" + colorReset)
			fmt.Print(rendered)
			if !strings.HasSuffix(rendered, "\n") {
				fmt.Println()
			}
		}
		messages = append(messages, openai.AssistantMessage(raw))
	}

	if err := scanner.Err(); err != nil {
		log.Println("input error:", err)
	}
}
