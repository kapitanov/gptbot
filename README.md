# gptbot

A telegram bot that uses LLM (Large Language Model) to transform text.

This bot is non-public, so you'll need to set up your own instance of this bot to use it.

## How to build and run

1. Clone git repository to any appropriate directory:

   ```shell
   cd /opt
   git clone https://github.com/kapitanov/gptbot.git
   cd gptbot
   ```

2. Create a `.env` file (see [configuration](#configuration) section below):

   ```env
   TELEGRAM_BOT_TOKEN=<telegram access token>
   TELEGRAM_BOT_ACCESS=<list of comma-separated telegram user ids and names>
   GPTBOT_LLM_PROVIDER=openai
   GPTBOT_LLM_URL=<place your LLM URL here>
   GPTBOT_LLM_TOKEN=<place your LLM token here>
   GPTBOT_LLM_MODEL=z-ai/glm-5.3,nousresearch/hermes-4-405b
   GPTBOT_LLM_PROMPT=./var/PROMPT.md
   GPTBOT_STORAGE_DIR=./var/data/
   GPTBOT_LLM_REASONING=medium
   ```

   You'll need to:

    * get an access token for openai.com [here](https://platform.openai.com/account/api-keys)
    * OR get an access token for openrouter [here](https://openrouter.ai/)
    * get a bot api token for Telegram [here](http://t.me/BotFather)

3. Build and run docker container:

   ```shell
   docker-compose up -d --build
   ```

## Configuration

This bot is configured via env variables:

| Variable               | Default      | Description                                                                                                     |
| ---------------------- | ------------ | --------------------------------------------------------------------------------------------------------------- |
| `TELEGRAM_BOT_TOKEN`   | Required     | Telegram bot API access token                                                                                   |
| `TELEGRAM_BOT_ACCESS`  | Required     | List of allowed Telegram usernames (or userIDs), comma separated                                                |
| `GPTBOT_LLM_PROVIDER`  | `openai`     | LLM provider: `openai` or `openrouter` (also readable from `LLM_PROVIDER`)                                      |
| `GPTBOT_LLM_URL`       | Per provider | URL of the LLM service (`https://api.openai.com/v1/` for OpenAI, `https://openrouter.ai/api/v1` for OpenRouter) |
| `GPTBOT_LLM_TOKEN`     | Empty        | Access token for the LLM                                                                                        |
| `GPTBOT_LLM_MODEL`     | Required     | Comma-separated list of models or a JSON array of model definitions; the first one is the default                |
| `GPTBOT_LLM_PROMPT`    | Required     | Path to the prompt file                                                                                         |
| `GPTBOT_STORAGE_DIR`   | Required     | Path to message history directory                                                                               |
| `GPTBOT_LLM_REASONING` | `minimal`    | Reasoning effort for the LLM (`none`, `minimal`, `low`, `medium`, `high`, `xhigh`)                              |
| `GPTBOT_LLM_STREAMING` | `false`      | Enable streaming LLM responses and live Telegram drafts (`true`/`false`)                                        |

## Streaming

Set `GPTBOT_LLM_STREAMING=true` to stream the LLM response into the chat while it is being generated.
The bot shows the partial answer through an ephemeral rich-message draft and, once generation finishes,
posts exactly one formatted message with the complete answer. Streaming is disabled by default.

## Model selection

`GPTBOT_LLM_MODEL` accepts either a comma-separated list of model names or a JSON array of
model definitions, and the first model is used by default.

```env
GPTBOT_LLM_MODEL=z-ai/glm-5.3,nousresearch/hermes-4-405b
```

A JSON item has the following fields:

| Field     | Required | Description                                                                                          |
| --------- | -------- | ---------------------------------------------------------------------------------------------------- |
| `model`   | Yes      | Primary model name                                                                                   |
| `cleanup` | No       | Cleanup model name; when set, the generated message is passed through this model before it is returned |
| `name`    | No       | Display name for the model selector                                                                  |

Default display names are `model` for entries without a cleanup model and
`model + cleanup-model` for entries with one.

```json
[
  { "model": "z-ai/glm-5.3", "cleanup": "openai/gpt-5-mini" },
  { "model": "nousresearch/hermes-4-405b", "name": "Hermes" }
]
```

The cleanup model fixes weird phrasing and tokenizer artifacts while keeping the original
meaning, lexicon and markup. Use it to get well-formed output from a lower-quality primary model.

The model is pinned to each conversation and survives `/clear`.

* `/model` prints the available models as an inline keyboard; press a button to pick one.
* `/model <name>` selects the model for the conversation (model and display names are case-insensitive).

## License

[MIT](LICENSE)
