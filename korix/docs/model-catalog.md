# Provider and model picker backend (experimental)

Owner-local authenticated routes:

- GET /v1/providers: honest adapter/credential/inference availability.
- GET /v1/models?provider=openrouter&q=search&candidates_only=true: live public
  catalog, fetched_at/expires_at/source, display name+model ID, context/output
  bounds, advertised tools/tool_choice/max_tokens and price metadata.
- GET /v1/credential-contract: opaque credential-reference/model-selection
  shapes and remaining gates. This is NOT key upload/storage or paid approval.

The user's frontend developer can build a searchable dropdown from these
routes. No frontend is implemented here. No browser request may set an endpoint,
model key, local file path or environment-variable override. Only the provider
public catalog is requested; no API key needed, read or transmitted. All routes
have the same local bearer/Host/Origin protection as run history. Unknown or
duplicate filters fail. Catalog snapshots cache for15minutes; expired data is
not returned as verified after refresh failure. This is on-demand discovery,
not background account polling. There is no unbounded retry loop.

OpenRouter public discovery is implemented. OpenAI and Anthropic are listed
but explicitly disabled/pending, not fake working adapters. Their discovery,
Messages/Responses inference protocols, pricing, credentials and quota/budget
rules need their own implementation and checks. Five/six-provider selection
is the product goal, not the current adapter count. No other provider names
are presented as ready. The shared Adapter interface is discovery only; it
does not imply all providers are OpenAI wire-compatible.

## Capability and price semantics

OpenRouter supported_parameters advertises tools/function calling, tool_choice
and max_tokens. A conservative catalog candidate additionally needs text input/
output, known nonnegative prompt/completion prices, no conditional overrides,
no mandatory reasoning and no declared expiry. Other entries remain visible as
unsupported/unverified. A candidate is NOT an enabled run: selectable_for_run
is false. Native API advertisement is not measured tool reliability or repair
intelligence. A provider endpoint can have different capabilities from the
aggregate model. Access, account availability, routing/provider pinning and a
safe native-tool probe still need checks before enabling it.

Prices arrive as USD PER TOKEN strings. Exact decimal math converts to USD per
million for display. They come from the advertised top provider, not a locked
routed quote, invoice, or full workload price. Conditional overrides are marked
and excluded from candidates; cache/search/request/other charges and reasoning
can change actual cost. Unknown/malformed/negative prices stay unknown, never
free. Zero published price does not prove no wallet/rate-limit risk. Refresh
and validate full endpoint pricing+token constraints before cost approval.
Pagination or incomplete/empty/oversized catalogs fail rather than appear complete.

## Credentials and approval: intentionally not complete

Selection uses provider+model_id+opaque credential_id and catalog timestamp,
with a separate paid_run_approval_id. Raw secrets never belong in URLs, scenario
YAML, run history, events, browser persistence or logs. Credential input and
sealed backend credential storage are NOT implemented yet. The reference
contract does not pretend a key is connected. There is no POST credential
endpoint and no caller-chosen secret file path. This project feature is not a
request for its owner to send keys in chat.

Model selection never starts inference or authorizes spending. Current local
API and comparison model execution remain disabled. Future execution needs
explicit whole-run/whole-comparison budget/privacy approval, provider-level
credential/spend-cap validation and bounded routing. OpenRouter GET /api/v1/key
can report per-key limits; no key inspection or key-limit mutation is done here.
The existing CLI broker's caps are not independent provider-side protection.

## Verification and sources

Automated tests use local catalog fixtures for decimal conversion, capability
filtering, missing prices, conditional reasoning/pricing, pagination rejection,
cache search/expiry, authentication, filter validation, secret-route absence and
model-selection rejection at run start. The opt-in cataloglive test calls ONLY
the public fixed OpenRouter models endpoint, no auth/inference. It successfully
parsed464entries in one observed fetch; counts change and are not hardcoded.
No real paid-provider repair or connected-key flow has been tested.

- https://openrouter.ai/api/v1/models
- https://openrouter.ai/docs/guides/overview/models
- https://openrouter.ai/docs/api/api-reference/models/list-all-models-and-their-properties
- https://openrouter.ai/docs/guides/features/tool-calling
- https://openrouter.ai/docs/api/api-reference/api-keys/get-current-api-key
- https://openrouter.ai/docs/api_reference/limits
- https://platform.openai.com/docs/api-reference/models/list
- https://platform.claude.com/docs/en/api/models/list
