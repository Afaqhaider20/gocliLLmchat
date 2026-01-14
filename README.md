## OpenRouter CLI Practice Project

This repository is a small **practice project in Go** to learn how to:

- Build a **CLI chat client** that talks to **OpenRouter** LLMs via the OpenAI-compatible API.
- Manage configuration with environment variables (API key in `.env`).
- Add **basic tool-calling style integrations** so the model can use external data:
  - Weather and simple clothing suggestions (IP-based location + Open-Meteo, with optional city like "weather in London").
  - Crypto prices (Bitcoin, Ethereum, AVAX, BNB) via CoinGecko.
  - Crypto market sentiment via the Fear & Greed Index API.

The goal is **learning**, not production readiness. The code trades completeness and robustness for readability and experimentation.

---

### Requirements

- Go 1.22+ installed
- An **OpenRouter API key** (`sk-or-v1-…`) from [openrouter.ai](https://openrouter.ai)

---

### Setup

1. **Clone / open the project**  
   Make sure your shell is in the project directory:

   ```bash
   cd /path/to/GolangProject
   ```

2. **Set your API key**

   Create a `.env` file in the project root:

   ```env
   OPENROUTER_API_KEY=sk-or-v1-xxxxxxxxxxxxxxxxxxxxxxxx
   ```

   The program loads this automatically at startup.

3. **Download dependencies**

   ```bash
   go mod tidy
   ```

---

### Running the CLI

From the project root:

```bash
go run main.go
```

You should see a banner like:

```text
OpenRouter Chat CLI
Model: mistralai/devstral-2512:free
Commands: /help  /clear  /exit
```

Then you can type directly into the prompt:

- Normal chat:

  ```text
  You » explain what this project does
  ```

- Help and commands:

  ```text
  You » /h
  ```

---

### Tool-style Integrations

This project implements a very lightweight version of “tool calling” driven by the **LLM itself**:

- For each user message, a small **planner prompt** asks the model which tools (if any) to use.
- The model returns a tiny JSON **tool plan** (e.g. use `weather`, `crypto`, `fear_greed`).
- Go executes those tools (HTTP calls), then feeds the results back into the conversation.
- A final LLM call answers the user in natural language based on the tool outputs.

#### Weather & Clothing

- Uses:
  - `https://geocoding-api.open-meteo.com/v1/search` to resolve city names like `Lahore`, `Stockholm`, or phrases like `weather in London` into latitude/longitude.
  - `http://ip-api.com/json/` **only as a fallback** when no city is mentioned.
  - `https://api.open-meteo.com/v1/forecast` for current temperature and wind.
- The model decides when to call the weather tool; the tool returns structured weather data, and the LLM turns it into a friendly answer (optionally including clothing suggestions).
- Example prompts:
  - `what's today's weather?`
  - `what's the weather in london and should I wear a jacket?`

#### Crypto Prices (CoinGecko)

- Uses `https://api.coingecko.com/api/v3/simple/price` to fetch USD prices.
- Supports **multiple coins in a single question** (planned by the LLM, executed in one API call):
  - Bitcoin (`bitcoin`, `btc`)
  - Ethereum (`ethereum`, `eth`)
  - Avalanche (`avalanche`, `avax`)
  - Binance Coin (`binance`, `bnb`)
- Example prompts:
  - `can you tell me bitcoin and eth prices in usd?`
  - `avax and bnb price right now`

#### Fear & Greed Index

- Uses `https://api.alternative.me/fng/?limit=1` to fetch the latest **crypto Fear & Greed Index**.
- Example prompts:
  - `what's the fear and greed index today?`
  - `what is the crypto sentiment?`

---



