# Local model preparation (no paid run approved)

The CLI does not silently read a file. From the repository root, `korix run --env-file .env ...` reads only the scenario model key from that explicit file. Keep `keyEnv: OPENROUTER_API_KEY` in the scenario. The shipped sample endpoint, model and prices remain placeholders pending a model decision. Do not run it unchanged.

The file parser accepts KEY=literal, optional `export `, and matching single or double quotes. It does not execute commands, expand variables, interpret backslash escapes or support multiline values/inline comments on the key line. Duplicate target keys, shell syntax and whitespace in the target value are refused. Other entries are ignored. A nonempty exported variable takes precedence and skips file reading. File values remain broker-local and are not exported to Docker subprocesses. Errors do not show values.

`agent.llm.reasoningEffort: none` explicitly requests thinking off through OpenRouter. Omit it only to retain the model default. When specified, the broker also requires provider parameter support rather than allowing unsupported options to be silently ignored. Verify the selected model supports none; mandatory-reasoning models may reject it. Hiding reasoning is not the same as turning it off.

.gitignore covers .env and .env.* but does not untrack an already committed file. Root .dockerignore excludes env files only for a root build context. Other build contexts need their own exclusion; never copy keys into an app or agent context. The shipped app and agent contexts are below test/agent-llm, outside a repo-root .env. Do not copy the key into YAML, Dockerfiles, app env or screenshots.

Before paid testing: approve the model and allowance, verify the independent key-level spend limit, current prices and privacy-compatible route. The application cap is not a billing guarantee. Reasoning, caching, long-context pricing and provider fees require separate checks. No live-model compatibility is claimed.

OpenRouter reasoning controls: https://openrouter.ai/docs/guides/best-practices/reasoning-tokens

The separately bounded operator-approved API path is described in [Flaskr model API gate](flaskr-real-model-api.md). Browser-selected models remain forbidden. Its real-Docker/paid execution is not yet validated.
