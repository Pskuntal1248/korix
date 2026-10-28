#!/usr/bin/env bash
# One explicit check entry point. Never reads .env or a provider key.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
mode=${1:---local}
if [[ "$mode" != --local && "$mode" != --docker ]]; then
  echo 'Usage: bash scripts/mode1-check.sh [--local|--docker]' >&2
  exit 2
fi
if [[ -z "${KORIX_NATIVE_PYTHON:-}" || ! -x "$KORIX_NATIVE_PYTHON" ]]; then
  echo 'Set KORIX_NATIVE_PYTHON to your Python with test/agent-llm/agent/requirements.txt installed.' >&2
  echo 'No packages are installed automatically by this script.' >&2
  exit 2
fi
command -v node >/dev/null || { echo 'Node runtime is required for the explicit Node own-app compatibility gate. No installation is attempted.' >&2; exit 2; }
node -e "require('node:sqlite')" || { echo 'Node with built-in node:sqlite required; no installation is attempted.' >&2; exit 2; }
"$KORIX_NATIVE_PYTHON" -c 'import langgraph, langchain_core' || exit 2
if [[ -z "${KORIX_NATIVE_POSTGRES:-}" || ! -x "$KORIX_NATIVE_POSTGRES/postgres" || ! -x "$KORIX_NATIVE_POSTGRES/initdb" || ! -x "$KORIX_NATIVE_POSTGRES/psql" ]]; then
  echo 'Set KORIX_NATIVE_POSTGRES to PostgreSQL16 binaries; required PG component checks cannot silently skip. No installation attempted.' >&2
  exit 2
fi
"$KORIX_NATIVE_POSTGRES/postgres" --version | grep -Eq 'PostgreSQL\) 16\.' || { echo 'Explicit PostgreSQL16 required.' >&2; exit 2; }
make check
(
  cd test/agent-llm/agent
  "$KORIX_NATIVE_PYTHON" -m unittest -v
)
go test -race -count=1 -v ./cmd/korix -run '^TestNativeLangGraph.*FakeProviderAndBackend$'
go test -race -count=1 -v ./cmd/korix -run '^Test(OwnedAppAPI|SourceAPI|GraphSourceAPI|NodeSourceAPI|NodeSQLiteGraphSourceAPI|ConfirmedProjectGraphSourceAPI)'
go test -race -count=1 -v ./internal/dockerbackend -run '^TestNative(Node)?SourceRepairWithFakeDocker$'
go test -race -count=1 -v ./internal/graphbackend -run '^TestNative(SourceRepair|NodeSQLiteSource|DependencyConfig|PortSQLite|NetworkIsolation|CPUQuota|SQLiteReplay|SQLiteRecovery|CompositeSQLite|FileConfig|AcknowledgedWork|JSONIncident|Diagnosis|MissingConfig)GraphWithFakeDocker$'
go test -race -count=1 -v ./internal/pglock ./internal/postgresdata ./internal/graphbackend ./cmd/korix -run Postgres
go test -tags dockerlive ./cmd/korix -run '^$'
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/seed-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/process-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/dependency-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/dependency-config-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/native-port-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/network-isolation-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/cpu-quota-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/composite-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/file-config-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/ack-work-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/json-incident-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/diagnosis-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/missing-config-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/recovery-scenario.yaml
./bin/korix admit --project . --runtime-policy test/multiservice/runtime-policy.json test/multiservice/replay-scenario.yaml
if [[ "$mode" == --docker ]]; then
  echo 'Real-Docker synthetic mode1 gates: builds public images/packages and creates labeled test resources.'
  echo 'No external model/provider key is used. This is not a model-intelligence test.'
  docker info >/dev/null
  go test -tags dockerlive -count=1 -v ./cmd/korix -run '^TestLiveNative(Incident|MultiService|ExplicitSeed|ProcessDataPreservation|DependencyDataRecovery|DependencyConfigRecovery|PortSQLiteRecovery|NetworkIsolation|CPUQuota|CompositeIdentity|FileConfig|AcknowledgedWork|JSONIncident|Diagnosis|MissingConfig|SQLiteRecovery|SQLiteReplay)CLI$'
  echo 'PASS: the selected synthetic real-Docker mode1 gates completed.'
else
  echo 'PASS: local contracts/native Python/fake-backend checks completed; real Docker NOT executed.'
fi
printf '%s\n' 'Neither outcome establishes full SREGym parity, arbitrary app import, live model competence or complete data/transaction correctness.'
